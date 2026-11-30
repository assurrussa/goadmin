package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/host"
	"github.com/assurrussa/goadmin/toolkit/datagrid"
)

type productData struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Stock       int64  `json:"stock"`
	Active      bool   `json:"active"`
	Available   string `json:"available"`
	Category    string `json:"category"`
	Status      string `json:"status"`
	Image       string `json:"image"`
}

// Status is intentionally absent from writable DTOs: only explicit commands change it.
type productInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Stock       int64  `json:"stock"`
	Active      bool   `json:"active"`
	Available   string `json:"available"`
	Category    string `json:"category"`
}

// UnpublishInput describes the operator's explanation for withdrawing a product.
type UnpublishInput struct {
	Reason string `json:"reason"`
}

func (p productData) input() productInput {
	return productInput{Name: p.Name, Description: p.Description, Stock: p.Stock, Active: p.Active, Available: p.Available, Category: p.Category}
}

type productRepo struct{ db *sql.DB }

var (
	productCategoryField = crud.Field{
		Key: "category", Label: "Category", Type: "select", Read: true, Create: true, Update: true,
		Options: []crud.Option{{Value: "standard", Label: "Standard"}, {Value: "premium", Label: "Premium"}},
	}
	productNameField  = crud.Field{Key: "name", Label: "Name", Description: "The product name appears in the catalog and in its activity history.", Type: "text", Read: true, Create: true, Update: true, Required: true, MaxLength: new(200)}
	productStockField = crud.Field{Key: "stock", Label: "Stock", Type: "number", Read: true, Create: true, Update: true, Minimum: new(0.0)}
	unpublishReason   = crud.ActionParam{Key: "reason", Label: "Причина", Description: "Explain why you are removing this product. The reason remains in the activity entry after deletion.", Type: "textarea", Required: true, TrimSpace: true, MaxLength: new(500)}
)

const (
	productColumns         = "id::text, revision::text, name, description, stock, active, available, category, status"
	productAuditInsert     = "INSERT INTO starter_product_events(owner_admin_id,product_id,action,reason) VALUES($1,$2,$3,$4)"
	unpublishProductUpdate = "UPDATE starter_products SET status='draft',revision=revision+1 WHERE owner_admin_id=$1 AND id::text=$2 AND revision::text=$3 AND status='published'"
)

func productScan(scanner interface{ Scan(...any) error }, withImage bool) (crud.Record[productData], error) {
	var r crud.Record[productData]
	fields := []any{&r.ID, &r.Revision, &r.Data.Name, &r.Data.Description, &r.Data.Stock, &r.Data.Active, &r.Data.Available, &r.Data.Category, &r.Data.Status}
	if withImage {
		fields = append(fields, &r.Data.Image)
	}
	err := scanner.Scan(fields...)
	if errors.Is(err, sql.ErrNoRows) {
		return r, crud.ErrNotFound
	}
	return r, err
}

func (r productRepo) get(ctx context.Context, actor host.Actor, id string) (crud.Record[productData], error) {
	const query = "SELECT " + productColumns + `, COALESCE((
		SELECT '/uploads/' || f.folder_path || '/' || f.filename
		FROM files f
		WHERE f.id=starter_products.image_file_id
		  AND f.manager_id=starter_products.owner_admin_id
		  AND f.object_id=starter_products.id AND f.object_type='starter_product'
		  AND f.deleted_at IS NULL AND f.folder_path LIKE 'media/v1/%'
		  AND f.mime_type IN ('image/png','image/jpeg')
	), '') FROM starter_products WHERE owner_admin_id=$1 AND id::text=$2`
	return productScan(r.db.QueryRowContext(ctx, query, actor.AdminID, id), true)
}

func (r productRepo) list(ctx context.Context, actor host.Actor, f datagrid.Filtered) ([]crud.Record[productData], int, error) {
	where, args := "owner_admin_id=$1", []any{actor.AdminID}
	add := func(column string, value any) {
		args = append(args, value)
		where += fmt.Sprintf(" AND %s=$%d", column, len(args))
	}
	if search := f.GetSearch(); search != "" {
		args = append(args, "%"+search+"%")
		where += fmt.Sprintf(" AND name ILIKE $%d", len(args))
	}
	for _, key := range []string{"category", "status", "active", "available", "stock", "name"} {
		if v, ok := f.GetFields()[key]; ok {
			if date, yes := v.(time.Time); yes {
				v = date.Format("2006-01-02")
			}
			add(key, v)
		}
	}
	var total int
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM starter_products WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sort := map[string]string{"id": "id", "name": "name", "stock": "stock", "active": "active", "available": "available", "status": "status", "category": "category"}[f.GetSortBy()]
	if sort == "" {
		sort = "id"
	}
	order := "ASC"
	if f.GetSortOrder() == "desc" {
		order = "DESC"
	}
	args = append(args, f.GetLimit(), f.GetOffset())
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("SELECT %s FROM starter_products WHERE %s ORDER BY %s %s,id LIMIT $%d OFFSET $%d", productColumns, where, sort, order, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	records := []crud.Record[productData]{}
	for rows.Next() {
		record, e := productScan(rows, false)
		if e != nil {
			return nil, 0, e
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	return records, total, nil
}

func validateProduct(p productInput) error {
	errs := crud.FieldErrors{}
	// PostgreSQL text must be valid UTF-8 and cannot contain a zero byte.
	const invalidText = "Invalid field value"
	if !validProductText(p.Name) {
		errs[productNameField.Key] = []string{invalidText}
	} else if err := productNameField.ValidateConstraints(p.Name); err != nil {
		errs[productNameField.Key] = []string{err.Error()}
	} else if strings.TrimSpace(p.Name) == "" {
		errs[productNameField.Key] = []string{"Name cannot be blank"}
	}
	if !validProductText(p.Description) {
		errs["description"] = []string{invalidText}
	}
	if err := productStockField.ValidateConstraints(p.Stock); err != nil {
		errs[productStockField.Key] = []string{err.Error()}
	}
	if p.Available != "" {
		if date, err := time.Parse(time.DateOnly, p.Available); err != nil || date.Year() < 1 {
			errs["available"] = []string{"Use YYYY-MM-DD"}
		}
	}
	if p.Category != "" && !slices.ContainsFunc(productCategoryField.Options, func(o crud.Option) bool { return o.Value == p.Category }) {
		errs["category"] = []string{"Choose a category"}
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

func validProductText(value string) bool {
	return utf8.ValidString(value) && strings.IndexByte(value, 0) < 0
}

func productAudit(ctx context.Context, tx *sql.Tx, actor host.Actor, id, action string, reason *string) error {
	_, err := tx.ExecContext(ctx, productAuditInsert, actor.AdminID, id, action, reason)
	return err
}

func (r productRepo) create(ctx context.Context, a host.Actor, p productInput) (crud.Record[productData], error) {
	if err := validateProduct(p); err != nil {
		return crud.Record[productData]{}, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return crud.Record[productData]{}, err
	}
	defer tx.Rollback()
	record, err := productScan(tx.QueryRowContext(ctx, "INSERT INTO starter_products(owner_admin_id,name,description,stock,active,available,category,status) VALUES($1,$2,$3,$4,$5,$6,$7,'draft') RETURNING "+productColumns, a.AdminID, p.Name, p.Description, p.Stock, p.Active, p.Available, p.Category), false)
	if err == nil {
		err = productAudit(ctx, tx, a, record.ID, "created", nil)
	}
	if err != nil {
		return record, err
	}
	if err := tx.Commit(); err != nil {
		return record, fmt.Errorf("%w: %v", crud.ErrUnknown, err)
	}
	return record, nil
}

func (r productRepo) update(ctx context.Context, a host.Actor, id, revision string, p productInput) (crud.Record[productData], error) {
	if err := validateProduct(p); err != nil {
		return crud.Record[productData]{}, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return crud.Record[productData]{}, err
	}
	defer tx.Rollback()
	record, err := productScan(tx.QueryRowContext(ctx, "UPDATE starter_products SET name=$4,description=$5,stock=$6,active=$7,available=$8,category=$9,revision=revision+1 WHERE owner_admin_id=$1 AND id::text=$2 AND revision::text=$3 RETURNING "+productColumns, a.AdminID, id, revision, p.Name, p.Description, p.Stock, p.Active, p.Available, p.Category), false)
	if errors.Is(err, crud.ErrNotFound) {
		err = crud.ErrConflict
	}
	if err == nil {
		err = productAudit(ctx, tx, a, id, "updated", nil)
	}
	if err != nil {
		return record, err
	}
	if err := tx.Commit(); err != nil {
		return record, fmt.Errorf("%w: %v", crud.ErrUnknown, err)
	}
	return record, nil
}

func (r productRepo) command(ctx context.Context, a host.Actor, id, revision, action string) error {
	var query string
	switch action {
	case "publish":
		query = "UPDATE starter_products SET status='published',revision=revision+1 WHERE owner_admin_id=$1 AND id::text=$2 AND revision::text=$3 AND status='draft'"
	case "deleted":
		query = "DELETE FROM starter_products WHERE owner_admin_id=$1 AND id::text=$2 AND revision::text=$3"
	default:
		return crud.ErrDenied
	}
	return r.applyCommand(ctx, a, id, revision, query, action, nil)
}

func (r productRepo) unpublish(ctx context.Context, a host.Actor, id, revision string, input UnpublishInput) error {
	reason, err := unpublishReason.Normalize(input.Reason)
	if err != nil {
		return crud.FieldErrors{unpublishReason.Key: {err.Error()}}
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = withdrawProduct(ctx, func(ctx context.Context, sql string, args ...any) withdrawalRow {
		return tx.QueryRowContext(ctx, sql, args...)
	}, a, id, revision, reason)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("%w: %v", crud.ErrUnknown, err)
	}
	return nil
}

func (r productRepo) applyCommand(ctx context.Context, a host.Actor, id, revision, query, action string, reason *string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, query, a.AdminID, id, revision)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return crud.ErrConflict
	}
	if err = productAudit(ctx, tx, a, id, action, reason); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("%w: %v", crud.ErrUnknown, err)
	}
	return nil
}

func productsModule(db *sql.DB, showImages bool) (host.Module, error) {
	r := productRepo{db}
	permission := func(action host.PermissionAction) host.PermissionKey {
		return host.NewPermissionKey("products", action)
	}
	fields := []crud.Field{
		productNameField,
		{Key: "description", Label: "Description", Type: "textarea", Read: true, Create: true, Update: true},
		productStockField,
		{Key: "active", Label: "Active", Type: "boolean", Read: true, Create: true, Update: true},
		{Key: "available", Label: "Available", Type: "date", Read: true, Create: true, Update: true},
		productCategoryField,
		{
			Key: "status", Label: "Status", Type: "select", Read: true,
			Options: []crud.Option{{Value: "draft", Label: "Draft"}, {Value: "published", Label: "Published"}},
		},
	}
	if showImages {
		fields = append(fields, crud.Field{Key: "image", Label: "Attached image", Type: "image", Read: true})
	}
	return crud.New(crud.Definition[productData, productInput, productInput]{
		Key: "products", BasePath: "/products", Title: "Products", Description: "Manage your catalog and review publication changes in Product activity.", Fields: fields, PageSize: 20, DefaultSort: "name", DefaultOrder: "asc",
		ListColumns: []crud.ListColumn{
			{Key: "name", Sortable: true},
			{Key: "stock", Sortable: true, Filterable: true},
			{Key: "active", Filterable: true},
			{Key: "available", Sortable: true, Filterable: true},
			{Key: "category", Filterable: true},
			{Key: "status", Filterable: true},
		},
		Permissions: crud.Permissions{Read: permission("read"), Create: permission("create"), Update: permission("update"), Delete: permission("delete")},
		Menu:        host.Menu{Sections: []host.Section{{Key: "products", Title: "Products", Items: []host.Item{{Name: "Products", Href: "/products", Icon: "users", PermissionKey: permission("read")}}}}},
		List:        r.list, Get: r.get, LoadSelected: func(ctx context.Context, a host.Actor, ids []string) ([]crud.Record[productData], error) {
			records := []crud.Record[productData]{}
			for _, id := range ids {
				record, err := r.get(ctx, a, id)
				if errors.Is(err, crud.ErrNotFound) {
					continue
				}
				if err != nil {
					return nil, err
				}
				records = append(records, record)
			}
			return records, nil
		},
		Create: r.create, Update: r.update,
		Delete: func(ctx context.Context, a host.Actor, id, revision string) error {
			return r.command(ctx, a, id, revision, "deleted")
		},
		Authorize: func(_ context.Context, _ host.Actor, op crud.Operation, record crud.Record[productData]) error {
			if op == "publish" && record.Data.Status != "draft" {
				return crud.ErrDenied
			}
			if op == "unpublish" && record.Data.Status != "published" {
				return crud.ErrDenied
			}
			return nil
		},
		Actions: []crud.Action[productData]{
			{Key: "publish", Label: "Опубликовать", Confirmation: "Опубликовать этот товар?", Permission: permission("publish"), Run: func(ctx context.Context, a host.Actor, id, revision string) error {
				return r.command(ctx, a, id, revision, "publish")
			}},
			crud.ActionWithParams[productData, UnpublishInput](
				crud.Action[productData]{Key: "unpublish", Label: "Снять с публикации", Description: "The product will become a draft. This action and its reason are recorded in Product activity.", Confirmation: "Снять этот товар с публикации?", Permission: permission("unpublish")},
				[]crud.ActionParam{unpublishReason}, r.unpublish,
			),
		},
	})
}

func migrateProducts(ctx context.Context, dsn string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(76110061)"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS starter_product_migrations(version bigint PRIMARY KEY)"); err != nil {
		return err
	}
	changes := []struct {
		version    int
		statements []string
	}{
		{1, []string{
			"CREATE TABLE IF NOT EXISTS starter_products(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,owner_admin_id bigint NOT NULL REFERENCES administrations(id) ON DELETE CASCADE,revision bigint NOT NULL DEFAULT 1,name text NOT NULL,description text NOT NULL,stock bigint NOT NULL,active boolean NOT NULL,available text NOT NULL,status text NOT NULL)",
			"CREATE TABLE IF NOT EXISTS starter_product_events(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,owner_admin_id bigint NOT NULL,product_id text NOT NULL,action text NOT NULL,created_at timestamptz NOT NULL DEFAULT NOW())",
		}},
		{2, []string{"ALTER TABLE starter_products ADD COLUMN IF NOT EXISTS category text NOT NULL DEFAULT ''"}},
		{3, []string{"ALTER TABLE starter_product_events ADD COLUMN reason text"}},
		{4, []string{createUnpublishRequests}},
		{5, nil},
		{6, []string{"ALTER TABLE starter_products ADD COLUMN image_file_id integer REFERENCES files(id) ON DELETE SET NULL"}},
		{7, protectProductImageAttachment},
		{8, []string{createProductImageProvenance}},
		{9, []string{createRemoteProductImageIntents, indexRemoteProductImageIntents}},
	}
	for _, change := range changes {
		var installed bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM starter_product_migrations WHERE version=$1)", change.version).Scan(&installed); err != nil {
			return err
		}
		if installed {
			continue
		}
		for _, statement := range change.statements {
			if _, err = tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
		if change.version == 5 {
			if err = migrateUnpublishHistory(ctx, tx); err != nil {
				return err
			}
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO starter_product_migrations(version) VALUES($1)", change.version); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("%w: %v", crud.ErrUnknown, err)
	}
	return nil
}
