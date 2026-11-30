//go:build integration

package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"mime/multipart"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

func productImageUploadTest(t *testing.T) (*sql.DB, productImageUploader, host.ReaderRequest, []byte) {
	t.Helper()
	db, dsn, owner := productTestDatabase(t, "products")
	ctx := t.Context()
	product, err := (productRepo{db}).create(ctx, owner, productInput{Name: "Draft"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := strconv.ParseInt(product.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := host.NewPgsqlClient(ctx, host.PgsqlConfig{DSN: dsn}, host.DiscardLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Close() })
	tx := host.NewTxManager(pg)
	queue, err := host.NewOutboxRuntime(tx, pg, host.DiscardLogger(), host.OutboxConfig{Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := host.NewLocalUploads(host.LocalUploadsConfig{Root: t.TempDir(), BaseURL: "https://admin.example.test/uploads"}, pg, tx, queue, nil, host.DiscardLogger())
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	if err := png.Encode(&body, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	policy := productImageUpload{db: pg, enabled: true}
	req := host.ReaderRequest{
		UploaderUUID: host.UserID(uuid.MustParse(owner.SubjectID)), ManagerID: owner.AdminID,
		ObjectType: productImageObject, ObjectID: host.ObjectID(id),
		Config: policy.GetConfig(ctx, host.UploadContext{}), FinalizationKey: uuid.NewString(),
	}
	uploader := productImageUploader{TaskUploader: runtime.Uploads.Service, db: pg, tx: tx}
	return db, uploader, req, body.Bytes()
}

func TestProductImageProvenanceSurvivesCompletionRetry(t *testing.T) {
	db, uploader, req, body := productImageUploadTest(t)
	ctx := t.Context()
	complete := func() (host.File, error) {
		return uploader.UploadReader(ctx, req, host.ReaderUploadInput{
			OriginalName: "image.png", Size: int64(len(body)), Reader: bytes.NewReader(body),
		})
	}
	file, err := complete()
	if err != nil || file.ID <= 0 {
		t.Fatalf("completion = %d, %v", file.ID, err)
	}
	repeated, err := complete()
	if err != nil || repeated.ID != file.ID {
		t.Fatalf("completion retry = %d, %v", repeated.ID, err)
	}
	var rows int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM starter_product_image_uploads WHERE file_id=$1", file.ID).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("provenance rows = %d, %v", rows, err)
	}
}

func TestProductImageBatchPreservesAcceptedPrefixAfterDatabaseError(t *testing.T) {
	db, uploader, req, imageBytes := productImageUploadTest(t)
	ctx := t.Context()
	// The isolated database has no files. The first upload can commit, while
	// recording the next file's provenance aborts its PostgreSQL transaction.
	if _, err := db.ExecContext(ctx, "ALTER TABLE starter_product_image_uploads ADD CHECK (file_id = 1)"); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, name := range []string{"first.png", "second.png", "third.png"} {
		part, err := writer.CreateFormFile("files", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(imageBytes); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	form, err := multipart.NewReader(&body, writer.Boundary()).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	defer form.RemoveAll()
	files, err := uploader.UploadBatch(ctx, host.BatchRequest{
		UploaderUUID: req.UploaderUUID, ManagerID: req.ManagerID, FileHeaders: form.File["files"],
		ObjectType: req.ObjectType, ObjectID: req.ObjectID, Config: req.Config,
	})
	var batchErr *host.UploadBatchError
	var pgErr *pgconn.PgError
	if !errors.As(err, &batchErr) || batchErr.FailedIndex != 1 || !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("second file error = %v", err)
	}
	if len(files) != 1 || files[0].OriginalFileName != "first.png" {
		t.Fatalf("accepted prefix = %+v", files)
	}
	var total, marked int
	const query = `SELECT count(*), count(p.file_id)
		FROM files f LEFT JOIN starter_product_image_uploads p ON p.file_id=f.id
		WHERE f.object_type=$1 AND f.object_id=$2`
	if err := db.QueryRowContext(ctx, query, req.ObjectType, req.ObjectID).Scan(&total, &marked); err != nil || total != 1 || marked != 1 {
		t.Fatalf("committed files = %d, provenance = %d, error = %v", total, marked, err)
	}
}

func TestDraftEditAndImageUseCurrentScopeAndRevision(t *testing.T) {
	db, dsn, owner := productTestDatabase(t, "products")
	ctx := t.Context()
	foreign := productTestActor(t, db, "00000000-0000-4000-8000-000000000002")
	repo := productRepo{db}
	product, err := repo.create(ctx, owner, productInput{Name: "Original", Description: "Keep", Stock: 7})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)

	edit, _ := json.Marshal(productDraftEdit{ProductID: product.ID, Revision: product.Revision, Name: new("New name")})
	if _, err := applyDraftEdit(ctx, conn, foreign, edit, ""); !errors.Is(err, crud.ErrConflict) {
		t.Fatalf("foreign edit = %v", err)
	}

	draft, err := applyDraftEdit(ctx, conn, owner, edit, "")
	if err != nil || draft.Revision != "2" {
		t.Fatalf("owner edit = %+v, %v", draft, err)
	}
	if _, err := applyDraftEdit(ctx, conn, owner, edit, ""); !errors.Is(err, crud.ErrConflict) {
		t.Fatalf("stale edit = %v", err)
	}
	after, err := repo.get(ctx, owner, product.ID)
	if err != nil || after.Data.Name != "New name" || after.Data.Description != "Keep" || after.Data.Stock != 7 {
		t.Fatalf("partial draft edit = %+v, %v", after, err)
	}

	const data = `{"fileUploader":{"status":"completed"},"presets":{"main":{"relativePath":"media/v1/test/image.png"}}}`
	var fileID string
	err = db.QueryRowContext(ctx, `INSERT INTO files
		(manager_id,object_type,object_id,original_filename,filename,folder_path,mime_type,size,slug)
		VALUES($1,$2,$3::text::integer,'image.png','image.png','media/v1/test','image/png',256,'draft-test')
		RETURNING id::text`, owner.AdminID, productImageObject, product.ID).Scan(&fileID)
	if err != nil {
		t.Fatal(err)
	}
	image, _ := json.Marshal(productImageAttachment{ProductID: product.ID, Revision: draft.Revision, FileID: fileID})
	if _, err := attachProductImage(ctx, conn, owner, image, ""); !errors.Is(err, mcp.ErrActionNotFound) {
		t.Fatalf("staging attachment = %v", err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE files SET data=$1::jsonb WHERE id=$2::text::integer", data, fileID); err != nil {
		t.Fatal(err)
	}
	if _, err := attachProductImage(ctx, conn, owner, image, ""); !errors.Is(err, mcp.ErrActionNotFound) {
		t.Fatalf("attachment without dedicated provenance = %v", err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO starter_product_image_uploads(file_id) VALUES($1::text::integer)", fileID); err != nil {
		t.Fatal(err)
	}
	if _, err := attachProductImage(ctx, conn, foreign, image, ""); !errors.Is(err, mcp.ErrActionNotFound) {
		t.Fatalf("foreign attachment = %v", err)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	attached, err := attachProductImage(ctx, tx, owner, image, "")
	if err != nil || attached.Revision != "3" || attached.Fields["file_id"] != fileID {
		t.Fatalf("attachment = %+v, %v", attached, err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	updated, err := repo.get(ctx, owner, product.ID)
	if err != nil || updated.Data.Image != "/uploads/media/v1/test/image.png" || updated.Revision != attached.Revision {
		t.Fatalf("product details = %+v, %v", updated, err)
	}
	for _, stmt := range []string{
		"UPDATE files SET deleted_at=now() WHERE id=$1::text::integer",
		"DELETE FROM files WHERE id=$1::text::integer",
	} {
		var pgErr *pgconn.PgError
		if _, err := db.ExecContext(ctx, stmt, fileID); !errors.As(err, &pgErr) || pgErr.Code != "23503" {
			t.Fatalf("attached file deletion must be rejected: %v", err)
		}
	}
	if _, err := attachProductImage(ctx, conn, owner, image, ""); !errors.Is(err, crud.ErrConflict) {
		t.Fatalf("duplicate attachment = %v", err)
	}
	if err := repo.command(ctx, owner, product.ID, attached.Revision, "publish"); err != nil {
		t.Fatal(err)
	}
	published, _ := json.Marshal(productDraftEdit{ProductID: product.ID, Revision: "4", Name: new("Rejected")})
	if _, err := applyDraftEdit(ctx, conn, owner, published, ""); !errors.Is(err, crud.ErrConflict) {
		t.Fatalf("published edit = %v", err)
	}

	var imageID string
	var audit int
	err = db.QueryRowContext(ctx, `SELECT image_file_id::text,
		(SELECT count(*) FROM starter_product_events WHERE product_id=p.id::text AND action IN ('image-attached','updated'))
		FROM starter_products p WHERE p.id=$1::text::bigint`, product.ID).Scan(&imageID, &audit)
	if err != nil || imageID != fileID || audit != 2 {
		t.Fatalf("image = %s, audit entries = %d, err = %v", imageID, audit, err)
	}
}
