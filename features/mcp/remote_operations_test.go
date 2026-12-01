package mcp //nolint:testpackage // Exercise the remote dispatch over the MCP SDK connection.

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/host"
	"github.com/assurrussa/goadmin/toolkit/datagrid"
)

func remoteOperationTestServer() *sdk.Server {
	return sdk.NewServer(&sdk.Implementation{Name: "remote-operation-test", Version: "v1"}, nil)
}

func remoteOperationTestConnect(t *testing.T, server *sdk.Server) *sdk.ClientSession {
	t.Helper()
	serverSide, clientSide := sdk.NewInMemoryTransports()
	ss, err := server.Connect(t.Context(), serverSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ss.Close()) })
	client := sdk.NewClient(&sdk.Implementation{Name: "remote-operation-test-client", Version: "v1"}, nil)
	cs, err := client.Connect(t.Context(), clientSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, cs.Close()) })
	return cs
}

func callRemoteOperation(t *testing.T, session *sdk.ClientSession, name string, args any) (*sdk.CallToolResult, string) {
	t.Helper()
	res, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	encoded, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	return res, string(encoded)
}

func TestRemoteOperationReadUsesCatalogScopeAndRechecksAdmission(t *testing.T) {
	actor := host.Actor{AdminID: 9, SubjectID: "test-subject"}
	resource := testResource()
	row := Record{ID: "12", Data: map[string]any{
		testGroupField: "9", testTitleField: "Visible reading", "host_only": "unprojected value",
	}}
	var allowed atomic.Bool
	allowed.Store(true)
	var searches, details atomic.Int32
	reader := ReadFuncs{
		ListFunc: func(_ context.Context, user host.Actor, filters datagrid.Filters) ([]Record, int, error) {
			searches.Add(1)
			if user != actor || filters.Fields[testGroupField] != "9" || filters.Page != 2 || filters.Limit != 3 {
				t.Errorf("unexpected reader authority or filters: actor=%v filters=%v", user, filters)
			}
			return []Record{row}, 4, nil
		},
		GetFunc: func(_ context.Context, user host.Actor, id string) (Record, error) {
			details.Add(1)
			if user != actor || id != row.ID {
				return Record{}, crud.ErrNotFound
			}
			return row, nil
		},
	}
	server := remoteOperationTestServer()
	entry := &catalogEntry{
		operation: OperationDescriptor{Policy: PolicyRead},
		handler:   &resourceHandler{resource: resource, reader: reader},
	}
	require.Error(t, addRemoteOperationTools(server, entry, actor, nil, ""))
	require.NoError(t, addRemoteOperationTools(server, entry, actor, func(context.Context) error {
		if !allowed.Load() {
			return host.ErrReadSessionDenied
		}
		return nil
	}, ""))
	confirmed := &catalogEntry{operation: OperationDescriptor{Policy: PolicyConfirmed}, handler: &actionHandler{}}
	require.Error(t, addRemoteOperationTools(server, confirmed, actor, func(context.Context) error { return nil }, ""))
	client := remoteOperationTestConnect(t, server)
	tools, err := client.ListTools(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, tools.Tools, 2)
	for _, tool := range tools.Tools {
		require.True(t, tool.Annotations.ReadOnlyHint)
	}

	const search = `{"group":"9","page":2,"page_size":3}`
	res, output := callRemoteOperation(t, client, resource.Search.ToolName, json.RawMessage(search))
	require.False(t, res.IsError)
	require.Contains(t, output, `"total":4`)
	require.Contains(t, output, `"id":"12"`)
	require.NotContains(t, output, "unprojected value")
	res, output = callRemoteOperation(t, client, resource.Detail.ToolName, map[string]any{testReadingID: "12"})
	require.False(t, res.IsError)
	require.Contains(t, output, `"notes":null`)
	allowed.Store(false)
	res, output = callRemoteOperation(t, client, resource.Detail.ToolName, map[string]any{testReadingID: "12"})
	require.True(t, res.IsError)
	require.Contains(t, output, `"error":"denied"`)
	require.NotContains(t, output, "Visible reading")
	require.EqualValues(t, 1, searches.Load())
	require.EqualValues(t, 1, details.Load())
}
