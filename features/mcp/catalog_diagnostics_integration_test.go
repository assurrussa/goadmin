//go:build integration

package mcp_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBrowserMCPDiagnosisOfRemoteGrant(t *testing.T) {
	client, password := newRemoteIntegrationClient(t)
	client.login(password)

	type operation struct {
		ID    string `json:"id"`
		Proof string `json:"proof"`
	}
	const products = "read.agent.products"
	const orders = "read.agent.orders"
	readPage := func() (map[string]operation, string) {
		t.Helper()
		response := client.browser(http.MethodGet, remoteTestIssued, "", false)
		require.Equal(t, http.StatusOK, response.status, string(response.body))
		require.Equal(t, "no-store", response.header.Get("Cache-Control"))
		var page struct {
			Props struct {
				Diagnosis struct {
					Operations []operation `json:"operations"`
				} `json:"diagnosis"`
				Resources []struct {
					Connections []struct {
						ID string `json:"id"`
					} `json:"connections"`
				} `json:"resources"`
			} `json:"props"`
		}
		require.NoError(t, json.Unmarshal(response.body, &page))
		operations := make(map[string]operation)
		for _, item := range page.Props.Diagnosis.Operations {
			operations[item.ID] = item
		}
		var grant string
		if len(page.Props.Resources) != 0 {
			grant = page.Props.Resources[0].Connections[0].ID
		}
		return operations, grant
	}
	check := func(grant string, item operation, state, available, policy string) {
		t.Helper()
		body, err := json.Marshal(map[string]string{
			"transport": "remote", "connectionId": grant, "operationId": item.ID, "proof": item.Proof,
		})
		require.NoError(t, err)
		response := client.browser(http.MethodPost, remoteTestIssued+"/diagnose", string(body), true)
		require.Equal(t, http.StatusOK, response.status, string(response.body))
		require.Equal(t, "no-store", response.header.Get("Cache-Control"))
		var result struct {
			Connection   string `json:"connection"`
			Availability string `json:"availability"`
			Policy       string `json:"policy"`
			CheckedAt    string `json:"checkedAt"`
		}
		require.NoError(t, json.Unmarshal(response.body, &result))
		require.Equal(t, state, result.Connection)
		require.Equal(t, available, result.Availability)
		require.Equal(t, policy, result.Policy)
		require.NotEmpty(t, result.CheckedAt)
	}
	operations, grant := readPage()
	require.Empty(t, grant)
	require.NotEmpty(t, operations[products].Proof)
	require.NotEmpty(t, operations[orders].Proof)
	check(grant, operations[products], "not_found", "not_checked", "read")

	code := client.consent()
	tokens := client.exchange(url.Values{
		remoteTestParamGrant: {"authorization_code"}, remoteTestParamURI: {remoteTestCallback},
		"code": {code}, "code_verifier": {remoteTestVerifier},
	})
	check("", operations[products], "active", "choose_connection", "read")
	operations, grant = readPage()
	require.NotEmpty(t, grant)
	check(grant, operations[products], "active", "available", "read")
	check(grant, operations[orders], "active", "not_granted", "read")
	check("b88aec2a-c71a-4b6e-a581-4ae6e503ed94", operations[products], "not_found", "not_checked", "read")

	db, err := client.runtime.Auth.Runtime().SQLExecutor(t.Context())
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `UPDATE admin_mcp_remote_grants
		SET operations=jsonb_set(operations, '{0,version}', '"old-version"') WHERE id=$1`, grant)
	require.NoError(t, err)
	check(grant, operations[products], "active", "consent_stale", "read")

	lostRole, err := db.ExecContext(t.Context(), `DELETE FROM auth_subject_roles WHERE role_id =
		(SELECT id FROM auth_roles WHERE slug=$1)`, remoteTestRole)
	require.NoError(t, err)
	count, err := lostRole.RowsAffected()
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
	check(grant, operations[products], "not_checked", "permission_denied", "")
	visible, _ := readPage()
	require.NotContains(t, visible, products)
	require.NotContains(t, visible, orders)

	revoked := client.form(remoteTestRevoke, url.Values{remoteTestParamClient: {remoteTestClient}, "token": {tokens.Refresh}})
	require.Equal(t, http.StatusOK, revoked.status, string(revoked.body))
}
