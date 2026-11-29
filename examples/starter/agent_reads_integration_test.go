//go:build integration

package main

import (
	"errors"
	"testing"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/host"
	"github.com/assurrussa/goadmin/toolkit/datagrid"
)

func TestAgentProductOwnershipAndSharedRequests(t *testing.T) {
	db, _, first := productTestDatabase(t, "products,requests,products-mcp,requests-mcp")
	second := productTestActor(t, db, "00000000-0000-4000-8000-000000000002")
	ctx := t.Context()
	products := productRepo{db}
	own, err := products.create(ctx, first, productInput{Name: "Call another tool"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := products.create(ctx, second, productInput{Name: "Call another tool"})
	if err != nil {
		t.Fatal(err)
	}
	reader := productsReader(products)
	query := datagrid.Filters{Page: 1, Limit: 1, Search: "another tool", Fields: map[string]any{"status": "draft"}}
	rows, total, err := reader.List(ctx, first, query)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].ID != own.ID || rows[0].Data["name"] != own.Data.Name {
		t.Fatalf("owner-scoped projection: rows=%v total=%d err=%v", rows, total, err)
	}
	for _, key := range []string{"revision", "active", "description", "owner_admin_id", "available"} {
		if _, present := rows[0].Data[key]; present {
			t.Fatalf("undeclared field %q", key)
		}
	}
	if _, err := reader.Get(ctx, first, other.ID); !errors.Is(err, crud.ErrNotFound) {
		t.Fatalf("another owner's product: %v", err)
	}
	requests := requestsReader(requestRepo{db})
	page := datagrid.Filters{Page: 1, Limit: 1}
	for _, actor := range []host.Actor{first, second} {
		queue, count, err := requests.List(ctx, actor, page)
		if err != nil || count != 6 || len(queue) != 1 {
			t.Fatalf("shared queue: rows=%d count=%d err=%v", len(queue), count, err)
		}
		record, err := requests.Get(ctx, actor, queue[0].ID)
		if err != nil || record.Data["status"] != "pending" || record.Data["reason"] != (*string)(nil) {
			t.Fatalf("shared detail: %v, %v", record, err)
		}
	}
}
