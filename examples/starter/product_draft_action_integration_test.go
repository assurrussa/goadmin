//go:build integration

package main

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/features/mcp"
)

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
