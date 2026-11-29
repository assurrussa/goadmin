package main

import (
	"context"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
	"github.com/assurrussa/goadmin/toolkit/datagrid"
)

func productsResource() mcp.Resource {
	fields := []mcp.Field{
		{Key: "name", Kind: mcp.Text, Description: "Product name."},
		{Key: "status", Kind: mcp.Text, Description: "Current publication status."},
		{Key: "stock", Kind: mcp.Integer, Description: "Number of units in stock."},
		{Key: "category", Kind: mcp.Text, Description: "Product category."},
	}
	return mcp.Resource{
		Name: "products", Path: "/agent/products", Permission: host.NewPermissionKey("products", "read"),
		Description: "Read products belonging to the connected operator.", RecordIDDescription: "Product ID.",
		Consent: mcp.Consent{Title: "Product connections", Description: "Allow this client to read your product catalog.", BackHref: "/products", BackText: "Products"},
		Search: &mcp.Search{
			ToolName: "search_products", Description: "Find your products by name and optional publication status.",
			Query: &mcp.Parameter{Name: "query", Kind: mcp.Text, Description: "Search within the product name."},
			Filters: []mcp.Filter{{FilterKey: "status", Parameter: mcp.Parameter{
				Name: "status", Kind: mcp.Text,
				Description: "Filter by publication status.", Enum: []string{"draft", "published"},
			}}}, Fields: fields,
		},
		Detail: &mcp.Detail{
			ToolName: "get_product", Description: "Read one of your products by its ID.",
			ID: mcp.Parameter{Name: "product_id", Kind: mcp.PositiveID, Required: true, Description: "ID from search_products."}, Fields: fields,
		},
	}
}

func requestsResource() mcp.Resource {
	fields := []mcp.Field{
		{Key: "subject", Kind: mcp.Text, Description: "Operator-provided request subject."},
		{Key: "status", Kind: mcp.Text, Description: "Current decision status."},
	}
	return mcp.Resource{
		Name: "requests", Path: "/agent/requests", Permission: host.NewPermissionKey("requests", "read"),
		Description: "Read the shared requests queue.", RecordIDDescription: "Request ID.",
		Consent: mcp.Consent{Title: "Request connections", Description: "Allow this client to read the requests queue and decision reasons.", BackHref: "/requests", BackText: "Requests"},
		Search: &mcp.Search{
			ToolName: "search_requests", Description: "Find requests in the queue by subject.",
			Query: &mcp.Parameter{Name: "query", Kind: mcp.Text, Description: "Search within the request subject."}, Fields: fields,
		},
		Detail: &mcp.Detail{
			ToolName: "get_request", Description: "Read a request and its recorded rejection reason, if present.",
			ID:     mcp.Parameter{Name: "request_id", Kind: mcp.PositiveID, Required: true, Description: "ID from search_requests."},
			Fields: append(fields, mcp.Field{Key: "reason", Kind: mcp.Text, Nullable: true, Description: "Operator-entered rejection reason."}),
		},
	}
}

func productsReader(r productRepo) mcp.ReadFuncs {
	return readProjection(r.list, r.get, func(p productData) map[string]any {
		return map[string]any{"name": p.Name, "status": p.Status, "stock": p.Stock, "category": p.Category}
	})
}

func requestsReader(r requestRepo) mcp.ReadFuncs {
	return readProjection(r.list, r.get, func(d requestData) map[string]any {
		return map[string]any{"subject": d.Subject, "status": d.Status, "reason": d.Reason}
	})
}

// Both transports read the same repository snapshot, with the same actor.
// Only the MCP declaration chooses which projected fields a tool returns.
func readProjection[T any](
	list func(context.Context, host.Actor, datagrid.Filtered) ([]crud.Record[T], int, error),
	get func(context.Context, host.Actor, string) (crud.Record[T], error),
	fields func(T) map[string]any,
) mcp.ReadFuncs {
	project := func(row crud.Record[T]) mcp.Record {
		return mcp.Record{ID: row.ID, Data: fields(row.Data)}
	}
	return mcp.ReadFuncs{
		ListFunc: func(ctx context.Context, actor host.Actor, f datagrid.Filters) ([]mcp.Record, int, error) {
			if actor.AdminID <= 0 {
				return nil, 0, crud.ErrDenied
			}
			rows, total, err := list(ctx, actor, f)
			if err != nil {
				return nil, 0, err
			}
			out := make([]mcp.Record, len(rows))
			for i, row := range rows {
				out[i] = project(row)
			}
			return out, total, nil
		},
		GetFunc: func(ctx context.Context, actor host.Actor, id string) (mcp.Record, error) {
			if actor.AdminID <= 0 {
				return mcp.Record{}, crud.ErrDenied
			}
			row, err := get(ctx, actor, id)
			if err != nil {
				return mcp.Record{}, err
			}
			return project(row), nil
		},
	}
}
