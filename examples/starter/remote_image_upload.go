package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

const (
	remoteImageModuleKey    = "product-image-remote-mcp"
	remoteImageOperationKey = "products-prepare-image-upload"
	remoteImageTransferKey  = "starter.product-image-transfer"
	remoteImageTransferPath = "/agent/product-image-transfer"
	remoteImageTTL          = 15 * time.Minute
)

const createRemoteProductImageIntents = `CREATE TABLE starter_remote_product_images (
	id uuid PRIMARY KEY,
	grant_id uuid NOT NULL,
	operation_id text NOT NULL,
	owner_admin_id bigint NOT NULL REFERENCES administrations(id) ON DELETE CASCADE,
	owner_subject_id uuid NOT NULL,
	product_id bigint NOT NULL REFERENCES starter_products(id) ON DELETE CASCADE,
	product_revision bigint NOT NULL CHECK (product_revision > 0),
	mime_type text NOT NULL CHECK (mime_type IN ('image/png', 'image/jpeg')),
	byte_count bigint NOT NULL CHECK (byte_count BETWEEN 1 AND 5242880),
	sha256 text NOT NULL CHECK (sha256 ~ '^[a-f0-9]{64}$'),
	expires_at timestamptz NOT NULL,
	tus_id uuid UNIQUE,
	file_id integer CHECK (file_id > 0),
	rejected_reason text CHECK (rejected_reason IN ('image_mismatch', 'invalid_image')),
	CHECK (file_id IS NULL OR tus_id IS NOT NULL),
	CHECK (rejected_reason IS NULL OR (file_id IS NULL AND tus_id IS NOT NULL))
)`

const indexRemoteProductImageIntents = `CREATE INDEX starter_remote_product_images_owner_expiry ON starter_remote_product_images(owner_admin_id, expires_at)`

type remoteImageInput struct {
	ProductID string `json:"product_id"`
	Revision  string `json:"revision"`
	MIME      string `json:"mime_type"`
	ByteCount string `json:"byte_count"`
	SHA256    string `json:"sha256"`
}

func remoteProductImageModule(cfg mcp.Config) (host.Module, error) {
	return mcp.DelegatedModule(cfg, mcp.DelegatedOperation{
		Namespace: "starter", Key: remoteImageOperationKey, Version: "1", Group: "Products",
		Path: "/agent/products-prepare-image-upload", Title: "Prepare a draft image transfer",
		Description: "Prepare a 15-minute private browser upload for a PNG or JPEG. Ask the signed-in owner to open the returned handoff path with the original image. After processing, use its file ID with the separate draft image attachment tool.",
		Scope:       "One exact PNG or JPEG up to 5 MiB for the current revision of an owned draft. This grants file staging only.",
		Requires:    []string{"crud.products", "uploads", remoteImageTransferKey}, RemoteOnly: true,
		ExecuteTool: "prepare_draft_product_image_upload", StatusTool: "get_draft_product_image_upload_receipt",
		Permissions: []host.PermissionKey{
			host.NewPermissionKey("products", "read"), host.NewPermissionKey("products", "update"),
			host.NewPermissionKey("uploads", "read"), host.NewPermissionKey("uploads", "create"),
		},
		Parameters: []mcp.Parameter{
			{Name: "product_id", Kind: mcp.PositiveID, Required: true, Description: "ID of the draft product you own."},
			{Name: "revision", Kind: mcp.PositiveID, Required: true, Description: "Current revision of the draft product."},
			{Name: "mime_type", Kind: mcp.Text, Required: true, Enum: []string{"image/png", "image/jpeg"}, Description: "Content type of the original image."},
			{Name: "byte_count", Kind: mcp.PositiveID, Required: true, Description: "Exact file byte count as a decimal string, up to 5242880."},
			{Name: "sha256", Kind: mcp.Text, Required: true, Description: "Original file SHA-256 as 64 lowercase hexadecimal characters."},
		},
		ResultFields: []mcp.Field{
			{Key: "handoff_path", Kind: mcp.Text, Description: "Same-origin browser handoff path for the signed-in owner."},
			{Key: "handoff_deadline", Kind: mcp.Text, Description: "UTC deadline for transferring the image."},
			{Key: "handoff_state", Kind: mcp.Text, Description: "The initial state is awaiting_upload."},
		},
		Normalize: normalizeRemoteImage, Apply: prepareRemoteImage, AuthorizeReceipt: authorizeDraftEditReceipt,
	})
}

func normalizeRemoteImage(version string, raw map[string]json.RawMessage) (json.RawMessage, error) {
	if version != "1" || len(raw) != 5 {
		return nil, crud.ErrInvalidQuery
	}
	var in remoteImageInput
	for key, field := range map[string]*string{
		"product_id": &in.ProductID, "revision": &in.Revision, "mime_type": &in.MIME,
		"byte_count": &in.ByteCount, "sha256": &in.SHA256,
	} {
		if json.Unmarshal(raw[key], field) != nil {
			return nil, crud.ErrInvalidQuery
		}
	}
	size, err := strconv.ParseInt(in.ByteCount, 10, 64)
	if err != nil || !canonicalPositiveID(in.ByteCount) || size > productImageMaxBytes ||
		!canonicalPositiveID(in.ProductID) || !canonicalPositiveID(in.Revision) ||
		(in.MIME != "image/png" && in.MIME != "image/jpeg") || !validRemoteImageSHA(in.SHA256) {
		return nil, crud.ErrInvalidQuery
	}
	return json.Marshal(in)
}

func validRemoteImageSHA(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func prepareRemoteImage(ctx context.Context, tx mcp.ActionTx, actor host.Actor, raw json.RawMessage, _ string) (mcp.OperationResult, error) {
	grantID, operationID, ok := mcp.RemoteOperationGrant(ctx)
	if !ok || operationID != "starter."+remoteImageOperationKey {
		return mcp.OperationResult{}, crud.ErrDenied
	}
	return createRemoteImageIntent(ctx, tx, actor, grantID, operationID, raw)
}

func createRemoteImageIntent(ctx context.Context, tx mcp.ActionTx, actor host.Actor, grantID, operationID string, raw json.RawMessage) (mcp.OperationResult, error) {
	var in remoteImageInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return mcp.OperationResult{}, err
	}
	// Serialize per owner so their active intents stay bounded even across drafts.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('starter-image-intents:'||$1::bigint::text,0))`, actor.AdminID); err != nil {
		return mcp.OperationResult{}, err
	}
	const draft = `SELECT 1 FROM starter_products WHERE owner_admin_id=$1 AND id=$2::text::bigint
		AND revision=$3::text::bigint AND status='draft' FOR SHARE`
	var marker int
	err := tx.QueryRow(ctx, draft, actor.AdminID, in.ProductID, in.Revision).Scan(&marker)
	if errors.Is(err, pgx.ErrNoRows) {
		return mcp.OperationResult{}, crud.ErrConflict
	}
	if err != nil {
		return mcp.OperationResult{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM starter_remote_product_images WHERE owner_admin_id=$1 AND expires_at < now() - interval '24 hours'`, actor.AdminID); err != nil {
		return mcp.OperationResult{}, err
	}
	const create = `INSERT INTO starter_remote_product_images(id,grant_id,operation_id,owner_admin_id,owner_subject_id,
		product_id,product_revision,mime_type,byte_count,sha256,expires_at)
		SELECT $1,$2::text::uuid,$3,$4,$5::text::uuid,$6::text::bigint,$7::text::bigint,$8,$9::text::bigint,$10, clock_timestamp()+$11::bigint*interval '1 second'
		WHERE (SELECT count(*) FROM starter_remote_product_images WHERE owner_admin_id=$4 AND expires_at>now()) < 16
		RETURNING expires_at`
	id := uuid.NewString()
	var deadline time.Time
	err = tx.QueryRow(ctx, create, id, grantID, operationID, actor.AdminID, actor.SubjectID, in.ProductID,
		in.Revision, in.MIME, in.ByteCount, in.SHA256, int64(remoteImageTTL/time.Second)).Scan(&deadline)
	if errors.Is(err, pgx.ErrNoRows) {
		return mcp.OperationResult{}, crud.ErrConflict
	}
	if err != nil {
		return mcp.OperationResult{}, err
	}
	return mcp.OperationResult{RecordID: in.ProductID, Revision: in.Revision, Fields: map[string]string{
		"handoff_path":     remoteImageTransferPath + "/" + id,
		"handoff_deadline": deadline.UTC().Format(time.RFC3339),
		"handoff_state":    "awaiting_upload",
	}}, nil
}
