package externalconsumer_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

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
