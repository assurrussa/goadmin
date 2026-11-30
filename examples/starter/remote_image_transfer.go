package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg" // Register the two accepted image formats for DecodeConfig.
	_ "image/png"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	uploadhost "github.com/assurrussa/gouploads/host"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

const (
	remoteImageChunkBytes = 1 << 20
	remoteImageTusVersion = "1.0.0"
	remoteImageMaxPixels  = 4_194_304
)

type remoteImageTransfer struct {
	catalog *mcp.Catalog
	origin  *url.URL
	db      host.StoragePgsqlClient
	tx      host.StoragePgsqlTxManager
	store   uploadhost.TusStore
	uploads host.TaskUploader
	files   host.FileRepository
}

type remoteImageIntent struct {
	id, grantID, operationID, mime, sha, tusID, rejectedReason string
	productID, revision, size, fileID                          int64
	expiresAt                                                  time.Time
}

type remoteImageResponse struct {
	FileID string `json:"file_id,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Status string `json:"status"`
}

func (h remoteImageTransfer) module() host.Module {
	return host.DefinedFeatureModule(host.ModuleDescriptor{
		Key: remoteImageTransferKey, Requires: []string{"crud.products", "uploads"},
		RouteNamespaces: []string{remoteImageTransferPath},
	}, h)
}

func (remoteImageTransfer) Descriptor() host.FeatureDescriptor {
	return host.FeatureDescriptor{Key: remoteImageTransferKey}
}

func (h remoteImageTransfer) Build(host.Menu) host.ExtensionBuilder {
	return func(app *host.App) (*host.Extension, error) {
		return host.NewExtension().WithRegister(func(routes *fiber.App) {
			h.register(routes, app.CurrentActor)
		}), nil
	}
}

func (h remoteImageTransfer) register(app *fiber.App, actor func(context.Context) (host.Actor, bool)) {
	path := remoteImageTransferPath + "/:id"
	app.Get(remoteImageTransferPath+"/client.js", func(c fiber.Ctx) error {
		c.Set(fiber.HeaderCacheControl, "no-store")
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set(fiber.HeaderContentType, "text/javascript; charset=utf-8")
		return c.SendString(remoteImageBrowserScript)
	})
	app.Get(path, h.authorize(actor, false, h.page))
	app.Post(path, h.authorize(actor, true, h.create))
	app.Head(path+"/tus", h.authorize(actor, true, h.head))
	app.Patch(path+"/tus", h.authorize(actor, true, h.patch))
	app.Post(path+"/tus/complete", h.authorize(actor, true, h.complete))
	app.Get(path+"/status", h.authorize(actor, false, h.status))
}

func (h remoteImageTransfer) authorize(actor func(context.Context) (host.Actor, bool), tus bool,
	work func(fiber.Ctx, context.Context, host.Actor, remoteImageIntent) error,
) fiber.Handler {
	return func(c fiber.Ctx) error {
		c.Set(fiber.HeaderCacheControl, "no-store")
		c.Set("Referrer-Policy", "no-referrer")
		c.Set("X-Content-Type-Options", "nosniff")
		if !h.validRequest(c) {
			return c.SendStatus(http.StatusForbidden)
		}
		id, err := uuid.Parse(c.Params("id"))
		if err != nil || id == uuid.Nil || id.String() != c.Params("id") {
			return c.SendStatus(http.StatusNotFound)
		}
		ctx := c.Context()
		owner, ok := actor(c)
		if !ok {
			return c.SendStatus(http.StatusUnauthorized)
		}
		err = h.tx.RunInTx(ctx, func(ctx context.Context) error {
			original, err := h.load(ctx, id, owner, false)
			if err != nil {
				return err
			}
			if err := h.catalog.RequireRemoteOperationGrant(ctx, owner, original.grantID, original.operationID); err != nil {
				return err
			}
			if err := h.lockDraft(ctx, owner, original); err != nil {
				return err
			}
			// Draft deletion cascades to its intents. Keep the same lock order.
			intent, err := h.load(ctx, id, owner, true)
			if err != nil {
				return err
			}
			if !intent.sameBinding(original) {
				return pgx.ErrNoRows
			}
			if err := h.requireLive(ctx, owner, intent); err != nil {
				return err
			}
			if tus {
				c.Set("Tus-Resumable", remoteImageTusVersion)
				if c.Get("Tus-Resumable") != remoteImageTusVersion {
					return c.SendStatus(http.StatusPreconditionFailed)
				}
				if intent.rejectedReason != "" {
					return c.Status(http.StatusUnprocessableEntity).JSON(remoteImageResponse{Status: intent.rejectedReason})
				}
			}
			return work(c, ctx, owner, intent)
		})
		if err != nil {
			c.Response().Header.Del(fiber.HeaderLocation)
			c.Response().Header.Del("Upload-Offset")
		}
		switch {
		case err == nil:
			return nil
		case errors.Is(err, pgx.ErrNoRows), errors.Is(err, host.ErrReadSessionDenied), errors.Is(err, host.ErrReadSessionEnded):
			return c.SendStatus(http.StatusNotFound)
		default:
			log.Printf("remote product image transfer: %T", err)
			return c.SendStatus(http.StatusServiceUnavailable)
		}
	}
}

func (h remoteImageTransfer) validRequest(c fiber.Ctx) bool {
	if !strings.EqualFold(c.Get(fiber.HeaderHost), h.origin.Host) || len(c.Request().Header.PeekAll(fiber.HeaderAuthorization)) != 0 {
		return false
	}
	if c.Method() == http.MethodGet || c.Method() == http.MethodHead {
		return true
	}
	// Canonical admin middleware checks the signed CSRF cookie and proof. This
	// additional exact-origin check applies even if the server permits CORS.
	origins := c.Request().Header.PeekAll(fiber.HeaderOrigin)
	return len(origins) == 1 && string(origins[0]) == h.origin.Scheme+"://"+h.origin.Host
}

func (i remoteImageIntent) sameBinding(other remoteImageIntent) bool {
	return i.grantID == other.grantID && i.operationID == other.operationID && i.productID == other.productID &&
		i.revision == other.revision && i.mime == other.mime && i.size == other.size && i.sha == other.sha && i.expiresAt.Equal(other.expiresAt)
}

func (h remoteImageTransfer) load(ctx context.Context, id uuid.UUID, owner host.Actor, lock bool) (remoteImageIntent, error) {
	query := `SELECT id::text,grant_id::text,operation_id,product_id,product_revision,mime_type,byte_count,sha256,
		expires_at,COALESCE(tus_id::text,''),COALESCE(file_id,0),COALESCE(rejected_reason,'')
		FROM starter_remote_product_images WHERE id=$1 AND owner_admin_id=$2 AND owner_subject_id=$3::text::uuid
		AND expires_at>clock_timestamp()`
	if lock {
		query += " FOR UPDATE"
	}
	var intent remoteImageIntent
	err := h.db.DB().QueryRow(ctx, "remoteImage.loadIntent", query, id, owner.AdminID, owner.SubjectID).
		Scan(&intent.id, &intent.grantID, &intent.operationID, &intent.productID, &intent.revision, &intent.mime,
			&intent.size, &intent.sha, &intent.expiresAt, &intent.tusID, &intent.fileID, &intent.rejectedReason)
	return intent, err
}

func (h remoteImageTransfer) lockDraft(ctx context.Context, owner host.Actor, intent remoteImageIntent) error {
	const query = `SELECT 1 FROM starter_products WHERE id=$1 AND owner_admin_id=$2 AND revision=$3 AND status='draft' FOR SHARE`
	var exists int
	return h.db.DB().QueryRow(ctx, "remoteImage.lockDraft", query, intent.productID, owner.AdminID, intent.revision).Scan(&exists)
}

func fixedRemoteImageName(mime string) string {
	if mime == "image/png" {
		return "draft-image.png"
	}
	return "draft-image.jpg"
}

func (h remoteImageTransfer) create(c fiber.Ctx, ctx context.Context, owner host.Actor, intent remoteImageIntent) error {
	if c.Get("Upload-Length") != strconv.FormatInt(intent.size, 10) || len(c.Request().Body()) != 0 ||
		c.Get("Upload-Metadata") != "" || c.Get("Upload-Defer-Length") != "" {
		return c.SendStatus(http.StatusBadRequest)
	}
	if intent.tusID == "" {
		name := fixedRemoteImageName(intent.mime)
		session, err := h.store.Create(ctx, uploadhost.TusCreateRequest{
			UploadLength: intent.size, OriginalName: name, FileName: name,
			OwnerID: owner.AdminID, OwnerUUID: host.UserID(uuid.MustParse(owner.SubjectID)),
		})
		if err != nil {
			return err
		}
		if _, err := h.db.DB().Exec(ctx, "remoteImage.setTus", `UPDATE starter_remote_product_images SET tus_id=$2::text::uuid WHERE id=$1::text::uuid`, intent.id, session.ID); err != nil {
			return err
		}
	}
	c.Set(fiber.HeaderLocation, remoteImageTransferPath+"/"+intent.id+"/tus")
	return c.SendStatus(http.StatusCreated)
}

func (h remoteImageTransfer) session(ctx context.Context, owner host.Actor, intent remoteImageIntent) (uploadhost.TusSession, error) {
	if intent.tusID == "" {
		return uploadhost.TusSession{}, pgx.ErrNoRows
	}
	session, err := h.store.Get(ctx, intent.tusID)
	if err == nil && (session.OwnerID != owner.AdminID || session.OwnerUUID != host.UserID(uuid.MustParse(owner.SubjectID)) || session.UploadLength != intent.size) {
		return uploadhost.TusSession{}, pgx.ErrNoRows
	}
	return session, err
}

func setRemoteImageOffset(c fiber.Ctx, offset int64) {
	c.Set("Upload-Offset", strconv.FormatInt(offset, 10))
}

func (h remoteImageTransfer) head(c fiber.Ctx, ctx context.Context, owner host.Actor, intent remoteImageIntent) error {
	c.Set("Upload-Length", strconv.FormatInt(intent.size, 10))
	if intent.fileID != 0 {
		setRemoteImageOffset(c, intent.size)
		return c.SendStatus(http.StatusOK)
	}
	session, err := h.session(ctx, owner, intent)
	if err != nil {
		return err
	}
	setRemoteImageOffset(c, session.Offset)
	return c.SendStatus(http.StatusOK)
}

func (h remoteImageTransfer) patch(c fiber.Ctx, ctx context.Context, owner host.Actor, intent remoteImageIntent) error {
	if c.Get(fiber.HeaderContentType) != "application/offset+octet-stream" || c.Get(fiber.HeaderContentEncoding) != "" {
		return c.SendStatus(http.StatusUnsupportedMediaType)
	}
	offset, err := strconv.ParseInt(c.Get("Upload-Offset"), 10, 64)
	if err != nil || offset < 0 || c.Get("Upload-Offset") != strconv.FormatInt(offset, 10) {
		return c.SendStatus(http.StatusBadRequest)
	}
	if intent.fileID != 0 {
		setRemoteImageOffset(c, intent.size)
		return c.SendStatus(http.StatusConflict)
	}
	session, err := h.session(ctx, owner, intent)
	if err != nil {
		return err
	}
	setRemoteImageOffset(c, session.Offset)
	if session.Offset != offset || session.Status != uploadhost.TusStatusActive {
		return c.SendStatus(http.StatusConflict)
	}
	chunk := c.Request().Body()
	if len(chunk) > remoteImageChunkBytes || int64(len(chunk)) > intent.size-offset {
		return c.SendStatus(http.StatusRequestEntityTooLarge)
	}
	updated, err := h.store.Append(ctx, intent.tusID, offset, chunk, "")
	if err != nil {
		return err
	}
	setRemoteImageOffset(c, updated)
	return c.SendStatus(http.StatusNoContent)
}

func (h remoteImageTransfer) complete(c fiber.Ctx, ctx context.Context, owner host.Actor, intent remoteImageIntent) error {
	if len(c.Request().Body()) != 0 {
		return c.SendStatus(http.StatusBadRequest)
	}
	if intent.fileID != 0 {
		return h.status(c, ctx, owner, intent)
	}
	session, err := h.session(ctx, owner, intent)
	if err != nil {
		return err
	}
	if session.Offset != intent.size {
		return c.SendStatus(http.StatusConflict)
	}
	select {
	case remoteImageDecodeSlots <- struct{}{}:
		defer func() { <-remoteImageDecodeSlots }()
	default:
		c.Set(fiber.HeaderRetryAfter, "1")
		return c.SendStatus(http.StatusTooManyRequests)
	}
	verified, verifyErr := h.verifyTus(ctx, intent)
	if err := h.requireLive(ctx, owner, intent); err != nil {
		return err
	}
	var problem remoteImageContentError
	if errors.As(verifyErr, &problem) {
		const reject = `UPDATE starter_remote_product_images SET rejected_reason=$2 WHERE id=$1::text::uuid`
		if _, err := h.db.DB().Exec(ctx, "remoteImage.reject", reject, intent.id, string(problem)); err != nil {
			return err
		}
		return c.Status(http.StatusUnprocessableEntity).JSON(remoteImageResponse{Status: string(problem)})
	}
	if verifyErr != nil {
		return verifyErr
	}
	policy := productImageUpload{}
	file, err := h.uploads.UploadReader(ctx, host.ReaderRequest{
		UploaderUUID: host.UserID(uuid.MustParse(owner.SubjectID)), ManagerID: owner.AdminID,
		ObjectType: productImageObject, ObjectID: host.ObjectID(intent.productID),
		Config: policy.GetConfig(ctx, host.UploadContext{}), FinalizationKey: verified.finalizationKey,
	}, host.ReaderUploadInput{
		OriginalName: fixedRemoteImageName(intent.mime), Size: intent.size, Reader: bytes.NewReader(verified.data),
	})
	if err != nil {
		return err
	}
	if _, err := h.db.DB().Exec(ctx, "remoteImage.complete", `UPDATE starter_remote_product_images SET file_id=$2 WHERE id=$1::text::uuid`, intent.id, file.ID); err != nil {
		return err
	}
	intent.fileID = file.ID
	return h.status(c, ctx, owner, intent)
}

func (h remoteImageTransfer) requireLive(ctx context.Context, owner host.Actor, intent remoteImageIntent) error {
	if !time.Now().Before(intent.expiresAt) {
		return pgx.ErrNoRows
	}
	return h.catalog.RequireRemoteOperationGrant(ctx, owner, intent.grantID, intent.operationID)
}

type remoteImageVerified struct {
	data            []byte
	finalizationKey string
}

type remoteImageContentError string

func (e remoteImageContentError) Error() string { return string(e) }

const (
	errRemoteImageMismatch remoteImageContentError = "image_mismatch"
	errRemoteImageInvalid  remoteImageContentError = "invalid_image"
)

// Decode runs under transfer and grant locks. Fail fast when other requests
// use both slots, bounding compressed-image memory across different actors.
var remoteImageDecodeSlots = make(chan struct{}, 2)

func (h remoteImageTransfer) verifyTus(ctx context.Context, intent remoteImageIntent) (remoteImageVerified, error) {
	staged, err := h.store.Complete(ctx, intent.tusID)
	if err != nil {
		return remoteImageVerified{}, err
	}
	if staged.Reader == nil {
		return remoteImageVerified{}, errors.New("local image transfer did not return a reader")
	}
	defer staged.Reader.Close()
	if !staged.Quarantined || staged.FinalizationKey == "" {
		return remoteImageVerified{}, errors.New("local image transfer did not return a private finalization key")
	}
	if staged.Size != intent.size {
		return remoteImageVerified{}, errRemoteImageMismatch
	}
	data, err := io.ReadAll(io.LimitReader(staged.Reader, intent.size+1))
	if err != nil {
		return remoteImageVerified{}, err
	}
	if int64(len(data)) != intent.size {
		return remoteImageVerified{}, errRemoteImageMismatch
	}
	if http.DetectContentType(data) != intent.mime {
		return remoteImageVerified{}, errRemoteImageInvalid
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != intent.sha {
		return remoteImageVerified{}, errRemoteImageMismatch
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || config.Width*config.Height > remoteImageMaxPixels {
		return remoteImageVerified{}, errRemoteImageInvalid
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return remoteImageVerified{}, errRemoteImageInvalid
	}
	return remoteImageVerified{data: data, finalizationKey: staged.FinalizationKey}, nil
}

func (h remoteImageTransfer) status(c fiber.Ctx, ctx context.Context, owner host.Actor, intent remoteImageIntent) error {
	if intent.rejectedReason != "" {
		return c.JSON(remoteImageResponse{Status: intent.rejectedReason})
	}
	response := remoteImageResponse{Status: "awaiting_upload"}
	if intent.fileID != 0 {
		file, err := h.files.GetByID(ctx, intent.fileID)
		if err != nil {
			return err
		}
		if file.ID != intent.fileID || file.ManagerID == nil || *file.ManagerID != owner.AdminID || file.ObjectType != productImageObject ||
			file.ObjectID == nil || int64(*file.ObjectID) != intent.productID || file.Size != intent.size || file.MimeType != intent.mime {
			return pgx.ErrNoRows
		}
		var confirmed int
		if err := h.db.DB().QueryRow(ctx, "remoteImage.provenance", `SELECT 1 FROM starter_product_image_uploads WHERE file_id=$1`, file.ID).Scan(&confirmed); err != nil {
			return err
		}
		switch {
		case file.Data != nil && file.Data.Uploader.Status == uploadhost.FileUploadTaskStatusFailed:
			response = remoteImageResponse{Status: "failed"}
		case host.IsFinalizedUpload(file):
			response = remoteImageResponse{FileID: strconv.FormatInt(file.ID, 10), SHA256: intent.sha, Status: "ready"}
		default:
			response = remoteImageResponse{FileID: strconv.FormatInt(file.ID, 10), SHA256: intent.sha, Status: "processing"}
		}
	}
	return c.JSON(response)
}

func (h remoteImageTransfer) maintain(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		if _, err := h.store.Cleanup(ctx, time.Now().Add(-time.Hour)); err != nil && ctx.Err() == nil {
			log.Printf("remote product image staging cleanup: %T", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
