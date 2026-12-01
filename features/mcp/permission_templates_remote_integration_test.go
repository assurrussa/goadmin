//go:build integration

package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"github.com/assurrussa/goauth/rbac"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

const (
	templateHTTPPath   = "/agent-connections/templates"
	remoteTemplatePath = templateHTTPPath + "?transport=remote"
)

func newTemplateTransportClient(t *testing.T) remoteIntegrationClient {
	t.Helper()
	catalog, err := mcp.NewCatalog(resourcesOrigin)
	require.NoError(t, err)
	productsModule, products := readOnlyResourceModule(t, catalog, "products", "A catalog product")
	ordersModule, _ := readOnlyResourceModule(t, catalog, "orders", "An unavailable order")
	upload, err := mcp.DelegatedModule(mcp.Config{Origin: resourcesOrigin, Catalog: catalog}, mcp.DelegatedOperation{
		Namespace: "test", Key: "remote-upload", Version: "1", Group: "Files", Scope: "A draft image",
		Path: "/agent/template-upload", Title: "Prepare a draft", Description: "Prepare a draft upload",
		RemoteOnly: true, ExecuteTool: "prepare_template_upload", StatusTool: "status_template_upload",
		Permissions: []host.PermissionKey{products.Permission},
		Normalize:   func(string, map[string]json.RawMessage) (json.RawMessage, error) { return json.RawMessage("{}"), nil },
		Apply: func(context.Context, mcp.ActionTx, host.Actor, json.RawMessage, string) (mcp.OperationResult, error) {
			return mcp.OperationResult{}, mcp.ErrActionNotFound
		},
		AuthorizeReceipt: func(context.Context, mcp.ActionTx, host.Actor, string) error { return mcp.ErrActionNotFound },
	})
	require.NoError(t, err)
	assembledCatalog, err := catalog.Module()
	require.NoError(t, err)
	remote, err := mcp.RemoteModule(mcp.RemoteConfig{
		Catalog: catalog, HMACKey: []byte(strings.Repeat("i", 32)),
		Clients: []mcp.RemoteClient{{ID: remoteTestClient, RedirectURI: remoteTestCallback}},
	})
	require.NoError(t, err)
	runtime, subject, password := newReadOnlyResourcesRuntime(t, remote, assembledCatalog, productsModule, ordersModule, upload)
	roles, err := runtime.Auth.Runtime().RBAC(nil)
	require.NoError(t, err)
	key := rbac.PermissionKey(products.Permission.String())
	_, err = roles.UpsertPermission(t.Context(), rbac.Permission{Key: key})
	require.NoError(t, err)
	const role = "permission-template-test"
	_, err = roles.CreateRole(t.Context(), rbac.Role{Slug: role, Name: role}, []rbac.PermissionKey{key})
	require.NoError(t, err)
	require.NoError(t, roles.AssignRole(t.Context(), subject, role))
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := remoteIntegrationClient{t: t, runtime: runtime, jar: jar}
	client.login(password)
	return client
}

func TestPermissionTemplatesIsolateNativeAndRemoteHTTP(t *testing.T) {
	client := newTemplateTransportClient(t)
	catalog := client.browser(http.MethodGet, remoteTestCatalog, "", false)
	require.Equal(t, http.StatusOK, catalog.status, string(catalog.body))
	var page struct {
		Props struct {
			Resources []mcp.OperationDescriptor `json:"resources"`
		} `json:"props"`
	}
	require.NoError(t, json.Unmarshal(catalog.body, &page))
	require.Len(t, page.Props.Resources, 1)
	read := page.Props.Resources[0]

	type templateResponse struct {
		Version   int64 `json:"version"`
		Templates []struct {
			ID         string   `json:"id"`
			Name       string   `json:"name"`
			Operations []string `json:"operations"`
		} `json:"templates"`
	}
	request := func(method, path, input string, status int) remoteIntegrationResponse {
		t.Helper()
		reply := client.browser(method, path, input, method == http.MethodPost)
		require.Equal(t, status, reply.status, "%s %s: %s", method, path, reply.body)
		return reply
	}
	create := func(path, name string, operation mcp.OperationDescriptor, status int) remoteIntegrationResponse {
		t.Helper()
		input := fmt.Sprintf(`{"action":"create","name":%q,"version":0,"operations":[{"id":%q,"policy":%q,"version":%q,"scope":%q}]}`,
			name, operation.ID, operation.Policy, operation.Version, operation.Scope)
		return request(http.MethodPost, path, input, status)
	}

	for _, value := range []string{"bad", "", "remote&transport=native"} {
		request(http.MethodGet, templateHTTPPath+"?transport="+value, "", http.StatusUnprocessableEntity)
	}
	upload := mcp.OperationDescriptor{ID: "test.remote-upload", Policy: mcp.PolicyDelegated, Version: "1", Scope: "A draft image"}
	orders := mcp.OperationDescriptor{ID: "read.agent.orders", Policy: mcp.PolicyRead, Version: read.Version}
	create(templateHTTPPath, "Unavailable native operation", upload, http.StatusUnprocessableEntity)
	create(remoteTemplatePath, "Unauthorized remote operation", orders, http.StatusUnprocessableEntity)
	nativeSaved := create(templateHTTPPath, "Native template", read, http.StatusOK)
	explicitNative := request(http.MethodGet, templateHTTPPath+"?transport=native", "", http.StatusOK)
	require.JSONEq(t, string(nativeSaved.body), string(explicitNative.body))
	require.JSONEq(t, `{"version":0,"templates":[]}`, string(request(http.MethodGet, remoteTemplatePath, "", http.StatusOK).body))
	remoteSaved := create(remoteTemplatePath, "Remote template", upload, http.StatusOK)
	var native, remote templateResponse
	require.NoError(t, json.Unmarshal(nativeSaved.body, &native))
	require.NoError(t, json.Unmarshal(remoteSaved.body, &remote))
	require.EqualValues(t, 1, native.Version)
	require.EqualValues(t, 1, remote.Version)
	require.Len(t, native.Templates, 1)
	require.Len(t, remote.Templates, 1)
	require.Equal(t, []string{upload.ID}, remote.Templates[0].Operations)
	for _, probe := range []struct {
		path string
		id   string
	}{
		{remoteTemplatePath, native.Templates[0].ID},
		{templateHTTPPath, remote.Templates[0].ID},
	} {
		input := fmt.Sprintf(`{"action":"delete","id":%q,"version":1}`, probe.id)
		request(http.MethodPost, probe.path, input, http.StatusNotFound)
	}
	require.JSONEq(t, string(nativeSaved.body), string(request(http.MethodGet, templateHTTPPath, "", http.StatusOK).body))
	require.JSONEq(t, string(remoteSaved.body), string(request(http.MethodGet, remoteTemplatePath, "", http.StatusOK).body))
}
