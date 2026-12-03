package main

import (
	"context"
	"database/sql"
	"strings"

	"github.com/assurrussa/goadmin/host"
)

type productSearch struct{ db *sql.DB }

func productSearchModule(db *sql.DB) host.Module {
	return host.FeatureModule(productSearch{db: db}, "crud.products")
}

func (productSearch) Descriptor() host.FeatureDescriptor {
	return host.FeatureDescriptor{Key: "starter.product-search"}
}

func (s productSearch) Build(host.Menu) host.ExtensionBuilder {
	return func(*host.App) (*host.Extension, error) {
		return host.NewExtension().WithSearchProviders(host.SearchProvider{
			Key:           "starter.products",
			Title:         host.SearchText{Text: "Products", RU: "Товары", EN: "Products"},
			PermissionKey: host.NewPermissionKey("products", "read"),
			Search:        s.search,
		}), nil
	}
}

var escapeProductSearch = strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_")

func (s productSearch) search(ctx context.Context, actor host.Actor, query string, limit int) ([]host.SearchItem, error) {
	const selectProducts = `SELECT id::text, name FROM starter_products
		WHERE owner_admin_id=$1 AND name ILIKE $2 ESCAPE E'\\'
		ORDER BY name, id LIMIT $3`
	pattern := "%" + escapeProductSearch.Replace(query) + "%"
	rows, err := s.db.QueryContext(ctx, selectProducts, actor.AdminID, pattern, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []host.SearchItem
	for rows.Next() {
		var item host.SearchItem
		if err := rows.Scan(&item.Key, &item.Title); err != nil {
			return nil, err
		}
		item.Href = "/products/records/" + item.Key
		records = append(records, item)
	}
	return records, rows.Err()
}
