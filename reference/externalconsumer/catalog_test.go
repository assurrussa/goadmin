package externalconsumer_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

func TestDelegatedOperationCanBeRegisteredFromPublicPackages(t *testing.T) {
	const origin = "https://admin.example.test"
	catalog, err := mcp.NewCatalog(origin)
	require.NoError(t, err)
	op, err := mcp.DelegatedModule(mcp.Config{Origin: origin, Catalog: catalog}, mcp.DelegatedOperation{
		Namespace: "consumer", Key: "relabel-note", Version: "1",
		Group: "Notes", Scope: "Own draft notes",
		Path: "/agent/relabel-note", Title: "Relabel note", Description: "Change one draft note label",
		ExecuteTool: "relabel_note", StatusTool: "get_note_label_change",
		Requires:     []string{"consumer.notes"},
		Permissions:  []host.PermissionKey{host.NewPermissionKey("notes", "update")},
		Parameters:   []mcp.Parameter{{Name: "label", Kind: mcp.Text, Required: true, Description: "New label."}},
		ResultFields: []mcp.Field{{Key: "label", Kind: mcp.Text, Description: "Saved label."}},
		Normalize: func(_ string, fields map[string]json.RawMessage) (json.RawMessage, error) {
			return json.Marshal(fields)
		},
		Apply: func(context.Context, mcp.ActionTx, host.Actor, json.RawMessage, string) (mcp.OperationResult, error) {
			return mcp.OperationResult{}, mcp.ErrActionNotFound
		},
		AuthorizeReceipt: func(context.Context, mcp.ActionTx, host.Actor, string) error {
			return mcp.ErrActionNotFound
		},
	})
	require.NoError(t, err)
	require.Contains(t, op.Descriptor().Requires, "consumer.notes")
	module, err := catalog.Module()
	require.NoError(t, err)
	require.Contains(t, module.Descriptor().Requires, op.Descriptor().Key)
}

func TestCatalogCanBeAssembledFromPublicPackages(t *testing.T) {
	const origin = "https://admin.example.test"
	catalog, err := mcp.NewCatalog(origin)
	require.NoError(t, err)
	adapter, err := mcp.Adapter(mcp.Config{
		Origin: origin, Catalog: catalog, CatalogOwnerModule: "crud.events",
	}, mcp.Resource{
		Path: "/agent/events", Name: "events", Description: "Read events",
		RecordIDDescription: "Event identifier", Permission: host.NewPermissionKey("events", "read"),
		Search: &mcp.Search{ToolName: "find_events", Description: "List events"},
	})
	require.NoError(t, err)
	require.Equal(t, "crud.events", adapter.ExpectedOwnerModule)
	module, err := catalog.Module()
	require.NoError(t, err)
	require.Equal(t, []string{"crud.events"}, module.Descriptor().Requires)
}
