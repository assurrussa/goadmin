//go:build integration

package mcp_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/assurrussa/goauth/rbac"
	"github.com/gofiber/fiber/v3"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

const (
	remoteTestResourcePath  = "/mcp"
	remoteTestIssuerPath    = "/mcp/oauth"
	remoteTestResourceMeta  = "/.well-known/oauth-protected-resource/mcp"
	remoteTestIssuerMeta    = "/.well-known/oauth-authorization-server/mcp/oauth"
	remoteTestAuthorize     = remoteTestIssuerPath + "/authorize"
	remoteTestToken         = remoteTestIssuerPath + "/token"
	remoteTestRevoke        = remoteTestIssuerPath + "/revoke"
	remoteTestRegister      = remoteTestIssuerPath + "/register"
	remoteTestClient        = "goadmin-integration-codex"
	remoteTestCallback      = "http://127.0.0.1:35285/callback"
	remoteTestLogin         = "/auth/login"
	remoteTestCatalog       = "/agent-connections"
	remoteTestIssued        = remoteTestCatalog + "/access"
	remoteTestVerifier      = "remote-integration-test-pkce-verifier-0123456789abcdef"
	remoteTestState         = "goadmin-integration-oauth-state"
	remoteTestParamClient   = "client_id"
	remoteTestParamGrant    = "grant_type"
	remoteTestParamURI      = "redirect_uri"
	remoteTestParamRefresh  = "refresh_token"
	remoteTestParamResource = "resource"
	remoteTestParamScope    = "scope"
	remoteTestProtocol      = "2026-07-28"
	remoteTestRole          = "remote-integration-reader"
)

type remoteIntegrationClient struct {
	t           *testing.T
	runtime     *host.Runtime
	jar         *cookiejar.Jar
	permissions []rbac.PermissionKey
}

type remoteIntegrationResponse struct {
	status int
	header http.Header
	body   []byte
}

func (r remoteIntegrationClient) send(request *http.Request) remoteIntegrationResponse {
	r.t.Helper()
	resp, err := r.runtime.App().Test(request, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
	require.NoError(r.t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(r.t, err)
	return remoteIntegrationResponse{status: resp.StatusCode, header: resp.Header, body: body}
}

func (r remoteIntegrationClient) newRequest(method, path, body string) *http.Request {
	r.t.Helper()
	return httptest.NewRequestWithContext(r.t.Context(), method, resourcesOrigin+path, strings.NewReader(body))
}

func (r remoteIntegrationClient) browser(method, path, body string, csrf bool) remoteIntegrationResponse {
	r.t.Helper()
	request := r.newRequest(method, path, body)
	for _, cookie := range r.jar.Cookies(request.URL) {
		request.AddCookie(cookie)
		if csrf && cookie.Name == resourcesCSRF {
			request.Header.Set("X-CSRF-Token", cookie.Value)
		}
	}
	if method != http.MethodGet {
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", resourcesOrigin)
		if strings.HasPrefix(path, remoteTestAuthorize) {
			request.Header.Set("Accept", "application/json")
			request.Header.Set("Referer", resourcesOrigin+path)
		}
		if csrf {
			require.NotEmpty(r.t, request.Header.Get("X-CSRF-Token"))
		}
	}
	inertiaPage := strings.HasPrefix(path, remoteTestAuthorize) || path == remoteTestCatalog || path == remoteTestIssued
	if path == "/auth/logout" || method == http.MethodGet && inertiaPage {
		request.Header.Set("X-Inertia", "true")
	}
	result := r.send(request)
	r.jar.SetCookies(request.URL, (&http.Response{Header: result.header}).Cookies())
	return result
}

func (r remoteIntegrationClient) form(path string, values url.Values) remoteIntegrationResponse {
	r.t.Helper()
	request := r.newRequest(http.MethodPost, path, values.Encode())
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r.send(request)
}

func (r remoteIntegrationClient) call(bearer, method string, params map[string]any) remoteIntegrationResponse {
	r.t.Helper()
	wire := maps.Clone(params)
	wire["_meta"] = map[string]any{
		sdk.MetaKeyProtocolVersion: remoteTestProtocol, sdk.MetaKeyClientCapabilities: map[string]any{},
	}
	input, err := json.Marshal(map[string]any{"id": 1, "jsonrpc": "2.0", "method": method, "params": wire})
	require.NoError(r.t, err)
	request := r.newRequest(http.MethodPost, remoteTestResourcePath, string(input))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("MCP-Protocol-Version", remoteTestProtocol)
	request.Header.Set("Mcp-Method", method)
	if name, ok := params["name"].(string); ok {
		request.Header.Set("Mcp-Name", name)
	}
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	return r.send(request)
}

func newRemoteIntegrationClient(t *testing.T) (remoteIntegrationClient, string) {
	t.Helper()
	catalog, err := mcp.NewCatalog(resourcesOrigin)
	require.NoError(t, err)
	productsModule, products := readOnlyResourceModule(t, catalog, "products", "Product over Remote MCP")
	ordersModule, orders := readOnlyResourceModule(t, catalog, "orders", "Unselected order")
	confirmed := catalogAction(t, catalog, products.Permission)
	catalogModule, err := catalog.Module()
	require.NoError(t, err)
	remote, err := mcp.RemoteModule(mcp.RemoteConfig{
		Catalog: catalog, HMACKey: []byte(strings.Repeat("i", 32)),
		Clients:                  []mcp.RemoteClient{{ID: remoteTestClient, RedirectURI: remoteTestCallback}},
		AllowChatGPTRegistration: true,
	})
	require.NoError(t, err)
	runtime, subject, password := newReadOnlyResourcesRuntime(t, remote, catalogModule, productsModule, ordersModule, confirmed)
	roles, err := runtime.Auth.Runtime().RBAC(nil)
	require.NoError(t, err)
	permissions := make([]rbac.PermissionKey, 0, 2)
	for _, capability := range []mcp.Resource{products, orders} {
		key := rbac.PermissionKey(capability.Permission.String())
		_, err = roles.UpsertPermission(t.Context(), rbac.Permission{Key: key})
		require.NoError(t, err)
		permissions = append(permissions, key)
	}
	_, err = roles.CreateRole(t.Context(), rbac.Role{Slug: remoteTestRole, Name: remoteTestRole}, permissions)
	require.NoError(t, err)
	require.NoError(t, roles.AssignRole(t.Context(), subject, remoteTestRole))
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return remoteIntegrationClient{t: t, runtime: runtime, jar: jar, permissions: permissions}, password
}

func TestRemoteModuleDisabledRoutes(t *testing.T) {
	runtime, _, _ := newReadOnlyResourcesRuntime(t)
	client := remoteIntegrationClient{t: t, runtime: runtime}
	registered := remoteIntegrationRoutes(runtime)
	for _, path := range []string{remoteTestResourceMeta, remoteTestIssuerMeta, remoteTestAuthorize} {
		require.NotContains(t, registered, http.MethodGet+" "+path)
		result := client.send(client.newRequest(http.MethodGet, path, ""))
		require.NotContains(t, string(result.body), "authorization_servers")
		require.NotContains(t, string(result.body), "authorization_endpoint")
		require.NotContains(t, string(result.body), "agent/RemoteConsent")
	}
	require.NotContains(t, registered, http.MethodPost+" "+remoteTestResourcePath)
	require.NotContains(t, registered, http.MethodPost+" "+remoteTestToken)
	result := client.call("", "tools/list", map[string]any{})
	require.Empty(t, result.header.Get("WWW-Authenticate"))
}

func (r remoteIntegrationClient) checkMetadata() {
	r.t.Helper()
	for _, path := range []string{remoteTestResourceMeta, remoteTestIssuerMeta} {
		wrongHost := r.newRequest(http.MethodGet, path, "")
		wrongHost.Host = "other.example.test"
		result := r.send(wrongHost)
		require.Equal(r.t, http.StatusMisdirectedRequest, result.status, "%s: %s", path, result.body)
	}
	protected := r.send(r.newRequest(http.MethodGet, remoteTestResourceMeta, ""))
	require.Equal(r.t, http.StatusOK, protected.status, string(protected.body))
	var metadata struct {
		Resource string   `json:"resource"`
		Issuers  []string `json:"authorization_servers"` //nolint:tagliatelle // OAuth wire format.
	}
	require.NoError(r.t, json.Unmarshal(protected.body, &metadata))
	require.Equal(r.t, resourcesOrigin+remoteTestResourcePath, metadata.Resource)
	require.Equal(r.t, []string{resourcesOrigin + remoteTestIssuerPath}, metadata.Issuers)
	issuer := r.send(r.newRequest(http.MethodGet, remoteTestIssuerMeta, ""))
	require.Equal(r.t, http.StatusOK, issuer.status, string(issuer.body))
	var published map[string]any
	require.NoError(r.t, json.Unmarshal(issuer.body, &published))
	require.Equal(r.t, resourcesOrigin+remoteTestToken, published["token_endpoint"])
	require.Equal(r.t, resourcesOrigin+remoteTestRegister, published["registration_endpoint"])
	require.Equal(r.t, []any{"S256"}, published["code_challenge_methods_supported"])
	unauthorized := r.call("", "tools/list", map[string]any{})
	require.Equal(r.t, http.StatusUnauthorized, unauthorized.status, string(unauthorized.body))
	require.Contains(r.t, unauthorized.header.Get("WWW-Authenticate"), resourcesOrigin+remoteTestResourceMeta)
}

func (r remoteIntegrationClient) checkDynamicRegistration() {
	r.t.Helper()
	const callback = "https://chatgpt.com/connector/oauth/fixture-browser"
	registration := fmt.Sprintf(`{"redirect_uris":[%q],"token_endpoint_auth_method":"none"}`, callback)
	request := r.newRequest(http.MethodPost, remoteTestRegister, registration)
	request.Header.Set("Content-Type", "application/json")
	response := r.send(request)
	require.Equal(r.t, http.StatusCreated, response.status, string(response.body))
	var registrationResult map[string]json.RawMessage
	require.NoError(r.t, json.Unmarshal(response.body, &registrationResult))
	var clientID string
	require.NoError(r.t, json.Unmarshal(registrationResult[remoteTestParamClient], &clientID))
	require.NotEmpty(r.t, clientID)
	require.NotContains(r.t, string(response.body), "client_secret")
}

func (r remoteIntegrationClient) login(password string) {
	r.t.Helper()
	initial := r.browser(http.MethodGet, remoteTestLogin, "", true)
	require.Equal(r.t, http.StatusOK, initial.status, string(initial.body))
	credentials := fmt.Sprintf(`{"email":%q,"password":%q}`, resourcesEmail, password)
	loggedIn := r.browser(http.MethodPost, remoteTestLogin, credentials, true)
	require.Contains(r.t, []int{http.StatusFound, http.StatusSeeOther}, loggedIn.status, string(loggedIn.body))
}

func (r remoteIntegrationClient) requireInvalidAuthorization(valid url.Values) {
	r.t.Helper()
	for key, value := range map[string]string{
		remoteTestParamClient: "goadmin-unknown-public-client",
		remoteTestParamURI:    "https://redirect.example.test/other",
	} {
		values := maps.Clone(valid)
		values.Set(key, value)
		result := r.browser(http.MethodGet, remoteTestAuthorize+"?"+values.Encode(), "", true)
		require.Equal(r.t, http.StatusBadRequest, result.status, "%s: %s", key, result.body)
		require.Empty(r.t, result.header.Get("Location"), key)
	}
}

func (r remoteIntegrationClient) requireStaleConsentDenied(path, decision string) {
	r.t.Helper()
	roles, err := r.runtime.Auth.Runtime().RBAC(nil)
	require.NoError(r.t, err)
	// Remove the unselected orders capability while keeping products authorized.
	require.NoError(r.t, roles.SetRolePermissions(r.t.Context(), remoteTestRole, r.permissions[:1]))
	stale := r.browser(http.MethodPost, path, decision, true)
	require.Equal(r.t, http.StatusForbidden, stale.status, string(stale.body))
	require.Empty(r.t, stale.header.Get("Location"))
	require.NoError(r.t, roles.SetRolePermissions(r.t.Context(), remoteTestRole, r.permissions))
}

func (r remoteIntegrationClient) consent() string {
	r.t.Helper()
	require.Contains(r.t, remoteIntegrationRoutes(r.runtime), http.MethodPost+" "+remoteTestAuthorize)
	digest := sha256.Sum256([]byte(remoteTestVerifier))
	values := url.Values{
		remoteTestParamClient: {remoteTestClient}, remoteTestParamURI: {remoteTestCallback}, "response_type": {"code"},
		remoteTestParamResource: {resourcesOrigin + remoteTestResourcePath}, remoteTestParamScope: {"read offline_access"},
		"state":                 {remoteTestState},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])},
	}
	r.requireInvalidAuthorization(values)
	path := remoteTestAuthorize + "?" + values.Encode()
	requested := r.browser(http.MethodGet, path, "", true)
	require.Equal(r.t, http.StatusOK, requested.status, string(requested.body))
	require.Equal(r.t, "DENY", requested.header.Get("X-Frame-Options"))
	require.Contains(r.t, strings.Join(requested.header.Values("Content-Security-Policy"), "\n"), "frame-ancestors 'none'")
	var page struct {
		Component string `json:"component"`
		Props     struct {
			Intent     string `json:"intent"`
			SubmitURL  string `json:"submitURL"` //nolint:tagliatelle // Existing browser wire format.
			Operations []struct {
				ID    string `json:"id"`
				Tools []struct {
					Name   string   `json:"name"`
					Fields []string `json:"fields"`
				} `json:"tools"`
			} `json:"operations"`
		} `json:"props"`
	}
	require.NoError(r.t, json.Unmarshal(requested.body, &page))
	require.Equal(r.t, "agent/RemoteConsent", page.Component)
	require.NotEmpty(r.t, page.Props.Intent)
	require.Equal(r.t, path, page.Props.SubmitURL)
	const products = "read.agent.products"
	offered := make([]string, 0, len(page.Props.Operations))
	for _, operation := range page.Props.Operations {
		offered = append(offered, operation.ID)
		if operation.ID == products {
			require.Len(r.t, operation.Tools, 1)
			require.Equal(r.t, "search_products", operation.Tools[0].Name)
			require.ElementsMatch(r.t, []string{"id", "title"}, operation.Tools[0].Fields)
		}
	}
	require.ElementsMatch(r.t, []string{products, "read.agent.orders"}, offered)
	decision := fmt.Sprintf(`{"intent":%q,"operations":[%q],"offline":true}`, page.Props.Intent, products)
	denied := r.browser(http.MethodPost, page.Props.SubmitURL, decision, false)
	require.Equal(r.t, 419, denied.status, string(denied.body))
	r.requireStaleConsentDenied(page.Props.SubmitURL, decision)
	approved := r.browser(http.MethodPost, page.Props.SubmitURL, decision, true)
	location, _, _ := strings.Cut(approved.header.Get("Location"), "?")
	require.Equal(r.t, http.StatusOK, approved.status, "location=%s body=%s", location, approved.body)
	var response struct {
		Redirect string `json:"redirect"`
	}
	require.NoError(r.t, json.Unmarshal(approved.body, &response))
	callback, err := url.Parse(response.Redirect)
	require.NoError(r.t, err)
	params := callback.Query()
	callback.RawQuery = ""
	require.Equal(r.t, remoteTestCallback, callback.String())
	require.Equal(r.t, remoteTestState, params.Get("state"))
	require.NotEmpty(r.t, params.Get("code"))
	return params.Get("code")
}

func remoteIntegrationRoutes(runtime *host.Runtime) []string {
	routes := runtime.App().GetRoutes(true)
	result := make([]string, 0, len(routes))
	for _, route := range routes {
		result = append(result, route.Method+" "+route.Path)
	}
	return result
}

type remoteIntegrationTokens struct {
	Access  string `json:"access_token"`  //nolint:tagliatelle // OAuth wire format.
	Refresh string `json:"refresh_token"` //nolint:tagliatelle // OAuth wire format.
	Type    string `json:"token_type"`    //nolint:tagliatelle // OAuth wire format.
}

func (r remoteIntegrationClient) exchange(values url.Values) remoteIntegrationTokens {
	r.t.Helper()
	values.Set(remoteTestParamClient, remoteTestClient)
	values.Set(remoteTestParamResource, resourcesOrigin+remoteTestResourcePath)
	response := r.form(remoteTestToken, values)
	require.Equal(r.t, http.StatusOK, response.status, string(response.body))
	contentTypes := response.header.Values("Content-Type")
	require.Len(r.t, contentTypes, 1)
	mediaType, _, err := mime.ParseMediaType(contentTypes[0])
	require.NoError(r.t, err)
	require.Equal(r.t, "application/json", mediaType)
	var tokens remoteIntegrationTokens
	require.NoError(r.t, json.Unmarshal(response.body, &tokens))
	require.Equal(r.t, "bearer", strings.ToLower(tokens.Type))
	require.NotEmpty(r.t, tokens.Access)
	require.NotEmpty(r.t, tokens.Refresh)
	return tokens
}

func (r remoteIntegrationClient) requireRead(token string) {
	r.t.Helper()
	tools := r.call(token, "tools/list", map[string]any{})
	require.Equal(r.t, http.StatusOK, tools.status, string(tools.body))
	var listed struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(r.t, json.Unmarshal(tools.body, &listed))
	require.Len(r.t, listed.Result.Tools, 1)
	require.Equal(r.t, "search_products", listed.Result.Tools[0].Name)
	read := r.call(token, "tools/call", map[string]any{"name": "search_products", "arguments": map[string]any{}})
	require.Equal(r.t, http.StatusOK, read.status, string(read.body))
	var called struct {
		Result struct {
			IsError bool `json:"isError"`
			Content struct {
				Rows []struct {
					ID    string `json:"id"`
					Title string `json:"title"`
				} `json:"rows"`
				Total int `json:"total"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	require.NoError(r.t, json.Unmarshal(read.body, &called))
	require.False(r.t, called.Result.IsError, string(read.body))
	require.Equal(r.t, 1, called.Result.Content.Total)
	require.Len(r.t, called.Result.Content.Rows, 1)
	require.Equal(r.t, "1", called.Result.Content.Rows[0].ID)
	require.Equal(r.t, "Product over Remote MCP", called.Result.Content.Rows[0].Title)
}

func (r remoteIntegrationClient) requireIssuedAccess() {
	r.t.Helper()
	response := r.browser(http.MethodGet, remoteTestIssued, "", false)
	require.Equal(r.t, http.StatusOK, response.status, string(response.body))
	var page struct {
		Component string `json:"component"`
		Props     struct {
			Resources []struct {
				Connections []struct {
					ClientID   string `json:"clientId"`
					Operations []struct {
						ID     string `json:"id"`
						Title  string `json:"title"`
						Policy string `json:"policy"`
					} `json:"operations"`
				} `json:"connections"`
			} `json:"resources"`
		} `json:"props"`
	}
	require.NoError(r.t, json.Unmarshal(response.body, &page))
	require.Equal(r.t, "agent/IssuedAccess", page.Component)
	require.Len(r.t, page.Props.Resources, 1)
	require.Len(r.t, page.Props.Resources[0].Connections, 1)
	connection := page.Props.Resources[0].Connections[0]
	require.Equal(r.t, remoteTestClient, connection.ClientID)
	require.Len(r.t, connection.Operations, 1)
	require.Equal(r.t, "read.agent.products", connection.Operations[0].ID)
	require.Equal(r.t, "read", connection.Operations[0].Policy)
	require.NotEmpty(r.t, connection.Operations[0].Title)
}

func TestRemoteModuleNativeConsentAndBearerLifecycle(t *testing.T) {
	client, password := newRemoteIntegrationClient(t)
	client.checkMetadata()
	client.checkDynamicRegistration()
	client.login(password)
	catalog := client.browser(http.MethodGet, remoteTestCatalog, "", false)
	require.Equal(t, http.StatusOK, catalog.status, string(catalog.body))
	var page struct {
		Props struct {
			RemoteURL string `json:"remoteURL"`
			Resources []struct {
				Remote bool `json:"remote"`
			} `json:"resources"`
		} `json:"props"`
	}
	require.NoError(t, json.Unmarshal(catalog.body, &page))
	require.Equal(t, resourcesOrigin+remoteTestResourcePath, page.Props.RemoteURL)
	require.NotEmpty(t, page.Props.Resources)
	for _, card := range page.Props.Resources {
		require.False(t, card.Remote)
	}
	code := client.consent()
	values := url.Values{
		remoteTestParamGrant: {"authorization_code"}, remoteTestParamURI: {remoteTestCallback},
		"code": {code}, "code_verifier": {remoteTestVerifier},
	}
	tokens := client.exchange(values)
	client.requireRead(tokens.Access)
	client.requireIssuedAccess()
	logout := client.browser(http.MethodDelete, "/auth/logout", "", true)
	require.Contains(t, []int{http.StatusFound, http.StatusSeeOther}, logout.status, string(logout.body))
	client.requireRead(tokens.Access)

	refreshValues := url.Values{
		remoteTestParamClient: {remoteTestClient}, remoteTestParamResource: {resourcesOrigin + remoteTestResourcePath},
		remoteTestParamGrant: {remoteTestParamRefresh}, remoteTestParamRefresh: {tokens.Refresh},
	}
	refreshValues.Set(remoteTestParamScope, "read write offline_access")
	escalated := client.form(remoteTestToken, refreshValues)
	require.Equal(t, http.StatusBadRequest, escalated.status, string(escalated.body))
	require.Contains(t, string(escalated.body), "invalid_scope")
	refreshValues.Del(remoteTestParamScope)
	newTokens := client.exchange(refreshValues)
	require.NotEqual(t, tokens.Access, newTokens.Access)
	require.NotEqual(t, tokens.Refresh, newTokens.Refresh)
	stale := client.call(tokens.Access, "tools/list", map[string]any{})
	require.Equal(t, http.StatusUnauthorized, stale.status, string(stale.body))
	client.requireRead(newTokens.Access)

	revoked := client.form(remoteTestRevoke, url.Values{remoteTestParamClient: {remoteTestClient}, "token": {newTokens.Refresh}})
	require.Equal(t, http.StatusOK, revoked.status, string(revoked.body))
	closed := client.call(newTokens.Access, "tools/list", map[string]any{})
	require.Equal(t, http.StatusUnauthorized, closed.status, string(closed.body))
	refresh := client.form(remoteTestToken, url.Values{
		remoteTestParamClient: {remoteTestClient}, remoteTestParamResource: {resourcesOrigin + remoteTestResourcePath},
		remoteTestParamGrant: {remoteTestParamRefresh}, remoteTestParamRefresh: {newTokens.Refresh},
	})
	require.Equal(t, http.StatusBadRequest, refresh.status, string(refresh.body))
	require.Contains(t, string(refresh.body), "invalid_grant")
}
