package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

const productDraftModuleKey = "product-draft-mcp"

type productDraftEdit struct {
	ProductID   string  `json:"product_id"`
	Revision    string  `json:"revision"`
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
}

func productDraftReadModule(cfg mcp.Config, repo productRepo) (host.Module, error) {
	resource := mcp.Resource{
		Name: "draft-products", Path: "/agent/draft-products", Permission: host.NewPermissionKey("products", "read"),
		Description: "Read the text and revision of a draft product you own.", RecordIDDescription: "Product ID.",
		Consent: mcp.Consent{Title: "Read draft product text", Description: "Read the name, description and revision of your own draft products.", BackHref: "/products", BackText: "Products"},
		Detail: &mcp.Detail{
			ToolName: "get_draft_product", Description: "Read your draft product before editing it.",
			ID: mcp.Parameter{Name: "product_id", Kind: mcp.PositiveID, Required: true, Description: "ID of the draft product."},
			Fields: []mcp.Field{
				{Key: "name", Kind: mcp.Text, Description: "Current product name."},
				{Key: "description", Kind: mcp.Text, Description: "Current product description."},
				{Key: "revision", Kind: mcp.PositiveID, Description: "Revision to submit with the edit."},
			},
		},
	}
	operation := mcp.ReadOperation{
		Namespace: "starter", Key: "products-read-draft", Version: "1",
		Group: "Products", Scope: "Own draft products. Name, description and revision.",
		Resource: resource,
	}
	return operation.Module(cfg, mcp.ReadFuncs{
		GetFunc: func(ctx context.Context, actor host.Actor, id string) (mcp.Record, error) {
			record, err := repo.get(ctx, actor, id)
			if err != nil {
				return mcp.Record{}, err
			}
			if record.Data.Status != "draft" {
				return mcp.Record{}, crud.ErrNotFound
			}
			return mcp.Record{ID: record.ID, Data: map[string]any{
				"name": record.Data.Name, "description": record.Data.Description, "revision": record.Revision,
			}}, nil
		},
	})
}

func productDraftModule(cfg mcp.Config) (host.Module, error) {
	return mcp.DelegatedModule(cfg, mcp.DelegatedOperation{
		Namespace: "starter", Key: "products-edit-draft", Version: "1",
		Group: "Products", Path: "/agent/products-edit-draft",
		Title: "Edit draft product text", Description: "Edit the name or description of a draft product you own.",
		Scope:       "Own draft products. Name and description only.",
		Requires:    []string{"crud.products"},
		ExecuteTool: "edit_draft_product", StatusTool: "get_draft_product_edit",
		Permissions: []host.PermissionKey{host.NewPermissionKey("products", "read"), host.NewPermissionKey("products", "update")},
		Parameters: []mcp.Parameter{
			{Name: "product_id", Kind: mcp.PositiveID, Required: true, Description: "ID of the draft product."},
			{Name: "revision", Kind: mcp.PositiveID, Required: true, Description: "Current revision of the draft product."},
			{Name: "name", Kind: mcp.Text, Description: "New name, up to 200 Unicode characters."},
			{Name: "description", Kind: mcp.Text, Description: "New description. Pass an empty string to clear it."},
		},
		ResultFields:     []mcp.Field{{Key: "event_id", Kind: mcp.PositiveID, Description: "ID of the product activity entry."}},
		Normalize:        normalizeDraftEdit,
		Apply:            applyDraftEdit,
		AuthorizeReceipt: authorizeDraftEditReceipt,
	})
}

func normalizeDraftEdit(version string, raw map[string]json.RawMessage) (json.RawMessage, error) {
	if version != "1" {
		return nil, crud.ErrInvalidQuery
	}
	var input productDraftEdit
	for key, value := range raw {
		var decoded *string
		if json.Unmarshal(value, &decoded) != nil || decoded == nil || !validProductText(*decoded) {
			return nil, crud.ErrInvalidQuery
		}
		switch key {
		case "product_id":
			input.ProductID = *decoded
		case "revision":
			input.Revision = *decoded
		case "name":
			input.Name = decoded
		case "description":
			input.Description = decoded
		default:
			return nil, crud.ErrInvalidQuery
		}
	}
	for _, value := range []string{input.ProductID, input.Revision} {
		if !canonicalPositiveID(value) {
			return nil, crud.ErrInvalidQuery
		}
	}
	if input.Name == nil && input.Description == nil {
		return nil, crud.ErrInvalidQuery
	}
	if input.Name != nil && (strings.TrimSpace(*input.Name) == "" || productNameField.ValidateConstraints(*input.Name) != nil) {
		return nil, crud.ErrInvalidQuery
	}
	return json.Marshal(input)
}

func applyDraftEdit(ctx context.Context, tx mcp.ActionTx, actor host.Actor, raw json.RawMessage, _ string) (mcp.OperationResult, error) {
	var input productDraftEdit
	if err := json.Unmarshal(raw, &input); err != nil {
		return mcp.OperationResult{}, err
	}
	const edit = `WITH changed AS (
		UPDATE starter_products
		SET name=COALESCE($4::text,name), description=COALESCE($5::text,description), revision=revision+1
		WHERE owner_admin_id=$1 AND id=$2::text::bigint AND revision=$3::text::bigint AND status='draft'
		RETURNING id::text, revision::text
	), audited AS (
		INSERT INTO starter_product_events(owner_admin_id,product_id,action)
		SELECT $1,id,'updated' FROM changed
		RETURNING id::text
	)
	SELECT changed.revision,audited.id FROM changed CROSS JOIN audited`
	var revision, eventID string
	err := tx.QueryRow(ctx, edit, actor.AdminID, input.ProductID, input.Revision, input.Name, input.Description).Scan(&revision, &eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		return mcp.OperationResult{}, crud.ErrConflict
	}
	if err != nil {
		return mcp.OperationResult{}, err
	}
	return mcp.OperationResult{RecordID: input.ProductID, Revision: revision, Fields: map[string]string{"event_id": eventID}}, nil
}

func authorizeDraftEditReceipt(ctx context.Context, tx mcp.ActionTx, actor host.Actor, id string) error {
	const owned = `SELECT 1 FROM starter_products WHERE owner_admin_id=$1 AND id=$2::text::bigint`
	var marker int
	if err := tx.QueryRow(ctx, owned, actor.AdminID, id).Scan(&marker); errors.Is(err, pgx.ErrNoRows) {
		return mcp.ErrActionNotFound
	} else {
		return err
	}
}
