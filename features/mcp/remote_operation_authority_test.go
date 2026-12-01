package mcp //nolint:testpackage // Tests internal native catalogue and shift visibility.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/host"
)

func TestRemoteOnlyOperationHasNoNativeRoutesOrShift(t *testing.T) {
	const origin = "https://admin.example.test"
	const namespace = "remote_file_fixture"
	catalog, err := NewCatalog(origin)
	require.NoError(t, err)
	operation := DelegatedOperation{
		Namespace: namespace, Key: "prepare", Version: "v1",
		Group: "Files", Scope: "One draft image", Path: "/agent/remote-file-fixture", Title: "Prepare image",
		Description: "Prepare a draft upload", ExecuteTool: "prepare_fixture", StatusTool: "status_fixture",
		RemoteOnly: true, Permissions: []host.PermissionKey{host.NewPermissionKey(namespace, "update")},
		Normalize: func(string, map[string]json.RawMessage) (json.RawMessage, error) { return json.RawMessage(`{}`), nil },
		Apply: func(context.Context, ActionTx, host.Actor, json.RawMessage, string) (OperationResult, error) {
			return OperationResult{}, nil
		},
		AuthorizeReceipt: func(context.Context, ActionTx, host.Actor, string) error { return nil },
	}
	module, err := DelegatedModule(Config{Origin: origin, Catalog: catalog}, operation)
	require.NoError(t, err)
	require.Empty(t, module.Descriptor().RouteNamespaces)
	require.True(t, catalog.entries[operation.Path].remoteOnly)
	_, hasDevice := catalog.shiftProxy()
	require.False(t, hasDevice)
	handler := actionHandler{delegated: &operation}
	available, err := handler.shiftAvailable(nil)
	require.NoError(t, err)
	require.False(t, available)
	_, _, hasRemoteGrant := RemoteOperationGrant(t.Context())
	require.False(t, hasRemoteGrant)
}
