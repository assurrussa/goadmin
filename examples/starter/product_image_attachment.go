package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

const (
	productImageModuleKey = "product-image-mcp"
	productImageObject    = "starter_product"
	productImageMaxBytes  = 5 << 20
)

type productImageUpload struct{ db *sql.DB }

func (s productImageUpload) CanUpload(ctx context.Context, upload host.UploadContext) error {
	id := upload.Metadata["entity_id"]
	if upload.UserID <= 0 || upload.Metadata["entity_type"] != productImageObject || !canonicalPositiveID(id) {
		return crud.ErrDenied
	}
	const scoped = `SELECT EXISTS(SELECT 1 FROM starter_products WHERE id=$1::text::bigint AND owner_admin_id=$2 AND status='draft')`
	var allowed bool
	if err := s.db.QueryRowContext(ctx, scoped, id, upload.UserID).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return crud.ErrDenied
	}
	return nil
}

func (productImageUpload) GetConfig(context.Context, host.UploadContext) *host.FileUploadConfig {
	return &host.FileUploadConfig{
		MaxFileSize: productImageMaxBytes, UploadDir: productImageObject,
		AllowedExtensions: []string{".jpg", ".jpeg", ".png"},
		AllowedMimeTypes: map[string][]string{
			".jpg": {"image/jpeg"}, ".jpeg": {"image/jpeg"}, ".png": {"image/png"},
		},
	}
}

func (productImageUpload) GetAfterJobs(context.Context, host.UploadContext) ([]host.FileEventAfterJob, error) {
	return nil, nil
}

type productImageAttachment struct {
	ProductID string `json:"product_id"`
	Revision  string `json:"revision"`
	FileID    string `json:"file_id"`
}

func productImageModule(cfg mcp.Config) (host.Module, error) {
	return mcp.DelegatedModule(cfg, mcp.DelegatedOperation{
		Namespace: "starter", Key: "products-attach-image", Version: "1", Group: "Products",
		Path: "/agent/products-attach-image", Title: "Attach a draft image",
		Description: "Attach a finalized PNG or JPEG to a draft product you own.",
		Scope:       "Files and draft products owned by this administrator. One image per product.",
		Requires:    []string{"crud.products", "uploads"},
		ExecuteTool: "attach_draft_product_image", StatusTool: "get_draft_product_image_attachment",
		Permissions: []host.PermissionKey{
			host.NewPermissionKey("products", "update"), host.NewPermissionKey("products", "read"),
			host.NewPermissionKey("uploads", "read"),
		},
		Parameters: []mcp.Parameter{
			{Name: "product_id", Kind: mcp.PositiveID, Required: true, Description: "ID of the draft product."},
			{Name: "revision", Kind: mcp.PositiveID, Required: true, Description: "Current revision of the draft product."},
			{Name: "file_id", Kind: mcp.PositiveID, Required: true, Description: "Finalized image ID."},
		},
		ResultFields: []mcp.Field{
			{Key: "file_id", Kind: mcp.PositiveID, Description: "ID of the attached image."},
			{Key: "event_id", Kind: mcp.PositiveID, Description: "ID of the product activity entry."},
		},
		Normalize: normalizeProductImageAttachment, Apply: attachProductImage, AuthorizeReceipt: authorizeDraftEditReceipt,
	})
}

func normalizeProductImageAttachment(version string, raw map[string]json.RawMessage) (json.RawMessage, error) {
	if version != "1" || len(raw) != 3 {
		return nil, crud.ErrInvalidQuery
	}
	var input productImageAttachment
	for key, field := range map[string]*string{"product_id": &input.ProductID, "revision": &input.Revision, "file_id": &input.FileID} {
		if json.Unmarshal(raw[key], field) != nil || !canonicalPositiveID(*field) {
			return nil, crud.ErrInvalidQuery
		}
	}
	return json.Marshal(input)
}

func attachProductImage(ctx context.Context, tx mcp.ActionTx, actor host.Actor, raw json.RawMessage, _ string) (mcp.OperationResult, error) {
	var input productImageAttachment
	if err := json.Unmarshal(raw, &input); err != nil {
		return mcp.OperationResult{}, err
	}
	if err := lockFinalizedProductImage(ctx, tx, actor, input); err != nil {
		return mcp.OperationResult{}, err
	}
	const attach = `WITH changed AS (
		UPDATE starter_products
		SET image_file_id=$4::text::bigint, revision=revision+1
		WHERE owner_admin_id=$1 AND id=$2::text::bigint AND revision=$3::text::bigint AND status='draft'
		  AND image_file_id IS DISTINCT FROM $4::text::bigint
		RETURNING id::text,revision::text
	), audited AS (
		INSERT INTO starter_product_events(owner_admin_id,product_id,action)
		SELECT $1,id,'image-attached' FROM changed
		RETURNING id::text
	)
	SELECT changed.revision,audited.id FROM changed CROSS JOIN audited`
	var revision, eventID string
	err := tx.QueryRow(ctx, attach, actor.AdminID, input.ProductID, input.Revision, input.FileID).Scan(&revision, &eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		return mcp.OperationResult{}, crud.ErrConflict
	}
	if err != nil {
		return mcp.OperationResult{}, err
	}
	return mcp.OperationResult{
		RecordID: input.ProductID, Revision: revision,
		Fields: map[string]string{"file_id": input.FileID, "event_id": eventID},
	}, nil
}

func lockFinalizedProductImage(ctx context.Context, tx mcp.ActionTx, actor host.Actor, input productImageAttachment) error {
	const lookup = `SELECT id,folder_path,filename,data FROM files
		WHERE id=$1::text::bigint AND manager_id=$2 AND object_type=$3 AND object_id=$4::text::bigint
		  AND deleted_at IS NULL AND size > 0 AND size <= $5 AND mime_type IN ('image/jpeg','image/png')
		FOR UPDATE`
	var file host.File
	var data []byte
	if err := tx.QueryRow(ctx, lookup, input.FileID, actor.AdminID, productImageObject, input.ProductID, productImageMaxBytes).
		Scan(&file.ID, &file.FolderPath, &file.FileName, &data); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return mcp.ErrActionNotFound
		}
		return err
	}
	if len(data) == 0 {
		return mcp.ErrActionNotFound
	}
	if err := json.Unmarshal(data, &file.Data); err != nil {
		return err
	}
	if !host.IsFinalizedUpload(file) {
		return mcp.ErrActionNotFound
	}
	return nil
}

func canonicalPositiveID(value string) bool {
	id, err := strconv.ParseInt(value, 10, 64)
	return err == nil && id > 0 && strconv.FormatInt(id, 10) == value
}
