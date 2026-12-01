package main

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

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

const createProductImageProvenance = `CREATE TABLE starter_product_image_uploads (
	file_id integer PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE
)`

var protectProductImageAttachment = []string{
	`ALTER TABLE starter_products DROP CONSTRAINT starter_products_image_file_id_fkey,
		ADD CONSTRAINT starter_products_image_file_id_fkey FOREIGN KEY (image_file_id) REFERENCES files(id) ON DELETE RESTRICT`,
	`CREATE INDEX starter_products_image_file_idx ON starter_products(image_file_id) WHERE image_file_id IS NOT NULL`,
	`WITH detached AS (
		UPDATE starter_products p SET image_file_id=NULL, revision=revision+1
		FROM files f WHERE p.image_file_id=f.id AND f.deleted_at IS NOT NULL
		RETURNING p.owner_admin_id,p.id::text
	)
	INSERT INTO starter_product_events(owner_admin_id,product_id,action)
	SELECT owner_admin_id,id,'image-detached' FROM detached`,
	`CREATE FUNCTION starter_reject_attached_file_delete() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF EXISTS (SELECT 1 FROM starter_products WHERE image_file_id=OLD.id) THEN
			RAISE EXCEPTION 'file is attached to a product' USING ERRCODE='23503';
		END IF;
		RETURN NEW;
	END
	$$`,
	`CREATE TRIGGER starter_reject_attached_file_delete
	BEFORE UPDATE OF deleted_at ON files FOR EACH ROW
	WHEN (OLD.deleted_at IS NULL AND NEW.deleted_at IS NOT NULL)
	EXECUTE FUNCTION starter_reject_attached_file_delete()`,
}

type productImageUpload struct {
	db      host.StoragePgsqlClient
	enabled bool
}

func (s productImageUpload) authorizeObject(ctx context.Context, upload host.UploadContext, action string, file host.File) error {
	if file.ObjectType != productImageObject {
		return nil
	}
	switch action {
	case "upload", "resume":
		if !s.enabled || !strings.EqualFold(strings.TrimSpace(upload.Metadata["context"]), productImageObject) {
			return crud.ErrDenied
		}
	case "delete":
		var installed bool
		const attachmentColumn = `SELECT EXISTS (
			SELECT 1 FROM pg_attribute
			WHERE attrelid=to_regclass('starter_products') AND attname='image_file_id' AND NOT attisdropped
		)`
		if err := s.db.DB().QueryRow(ctx, "productImageUploads.installed", attachmentColumn).Scan(&installed); err != nil {
			return crud.ErrDenied
		}
		if !installed {
			return nil
		}
		var linked bool
		const attached = `SELECT EXISTS(SELECT 1 FROM starter_products WHERE image_file_id=$1)`
		if err := s.db.DB().QueryRow(ctx, "productImageUploads.attached", attached, file.ID).Scan(&linked); err != nil || linked {
			return crud.ErrDenied
		}
	}
	return nil
}

func (s productImageUpload) CanUpload(ctx context.Context, upload host.UploadContext) error {
	id := upload.Metadata["entity_id"]
	if _, err := strconv.ParseInt(id, 10, 32); err != nil ||
		upload.UserID <= 0 || upload.Metadata["entity_type"] != productImageObject || !canonicalPositiveID(id) {
		return crud.ErrDenied
	}
	const scoped = `SELECT EXISTS(SELECT 1 FROM starter_products WHERE id=$1::text::bigint AND owner_admin_id=$2 AND status='draft')`
	var allowed bool
	if err := s.db.DB().QueryRow(ctx, "productImageUploads.canUpload", scoped, id, upload.UserID).Scan(&allowed); err != nil {
		return errors.New("draft image upload authorization is unavailable")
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

// Keep provenance in the same transaction as the file and GoUploads' outbox.
// The dedicated strategy supplies UploadDir before GoUploads resolves the
// storage path. An upload's form fields cannot supply this policy value.
type productImageUploader struct {
	host.TaskUploader
	db host.StoragePgsqlClient
	tx host.StoragePgsqlTxManager
}

func (s productImageUploader) ValidateUploadConfig(config *host.FileUploadConfig) error {
	if validator, ok := s.TaskUploader.(interface {
		ValidateUploadConfig(*host.FileUploadConfig) error
	}); ok {
		return validator.ValidateUploadConfig(config)
	}
	return nil
}

func (s productImageUploader) UploadBatch(ctx context.Context, req host.BatchRequest) ([]host.File, error) {
	if req.ObjectType != productImageObject || len(req.FileHeaders) == 0 {
		return s.TaskUploader.UploadBatch(ctx, req)
	}
	// Keep each accepted file durable before starting the next upload, as the
	// underlying batch contract does. PostgreSQL may abort the failed file's tx.
	files := make([]host.File, 0, len(req.FileHeaders))
	for index, header := range req.FileHeaders {
		file, err := s.UploadSingle(ctx, host.SingleRequest{
			UploaderUUID: req.UploaderUUID, ManagerID: req.ManagerID, UserID: req.UserID, FileHeader: header,
			ObjectType: req.ObjectType, ObjectID: req.ObjectID, DeletedID: req.DeletedID,
			AfterJobs: req.AfterJobs, Config: req.Config,
		})
		if err != nil {
			if len(files) == 0 {
				return nil, err
			}
			return files, &host.UploadBatchError{FailedIndex: index, Err: err}
		}
		files = append(files, file)
	}
	return files, nil
}

func (s productImageUploader) UploadSingle(ctx context.Context, req host.SingleRequest) (host.File, error) {
	return s.recordOne(ctx, req.ObjectType, req.Config, func(txCtx context.Context) (host.File, error) {
		return s.TaskUploader.UploadSingle(txCtx, req)
	})
}

func (s productImageUploader) UploadReader(ctx context.Context, req host.ReaderRequest, input host.ReaderUploadInput) (host.File, error) {
	return s.recordOne(ctx, req.ObjectType, req.Config, func(txCtx context.Context) (host.File, error) {
		return s.TaskUploader.UploadReader(txCtx, req, input)
	})
}

func (s productImageUploader) UploadStored(ctx context.Context, req host.ReaderRequest, stored host.UploadedFile) (host.File, error) {
	return s.recordOne(ctx, req.ObjectType, req.Config, func(txCtx context.Context) (host.File, error) {
		return s.TaskUploader.UploadStored(txCtx, req, stored)
	})
}

func (s productImageUploader) recordOne(ctx context.Context, objectType host.ObjectType, config *host.FileUploadConfig, upload func(context.Context) (host.File, error)) (host.File, error) {
	if objectType != productImageObject {
		return upload(ctx)
	}
	if config == nil || config.UploadDir != productImageObject {
		return host.File{}, host.ClientError{Message: "product images require the dedicated upload context"}
	}
	var file host.File
	err := s.tx.RunInTx(ctx, func(txCtx context.Context) error {
		var err error
		file, err = upload(txCtx)
		if err != nil {
			return err
		}
		const record = `INSERT INTO starter_product_image_uploads(file_id) VALUES($1) ON CONFLICT DO NOTHING`
		_, err = s.db.DB().Exec(txCtx, "productImageUploads.record", record, file.ID)
		return err
	})
	if err != nil {
		return host.File{}, err
	}
	return file, nil
}

type productImageAttachment struct {
	ProductID string `json:"product_id"`
	Revision  string `json:"revision"`
	FileID    string `json:"file_id"`
}

func productImageModule(cfg mcp.Config) (host.Module, error) {
	resultFields := []mcp.Field{
		{Key: "file_id", Kind: mcp.PositiveID, Description: "ID of the attached image."},
		{Key: "event_id", Kind: mcp.PositiveID, Description: "ID of the product activity entry."},
	}
	return mcp.DelegatedModule(cfg, mcp.DelegatedOperation{
		Namespace: "starter", Key: "products-attach-image", Version: "2", Group: "Products",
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
		ResultFields: resultFields, PreviousResultFields: map[string][]mcp.Field{"1": resultFields},
		Normalize: normalizeProductImageAttachment, Apply: attachProductImage, AuthorizeReceipt: authorizeDraftEditReceipt,
	})
}

func normalizeProductImageAttachment(version string, raw map[string]json.RawMessage) (json.RawMessage, error) {
	if (version != "1" && version != "2") || len(raw) != 3 {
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
		  AND EXISTS (SELECT 1 FROM starter_product_image_uploads WHERE file_id=files.id)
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
