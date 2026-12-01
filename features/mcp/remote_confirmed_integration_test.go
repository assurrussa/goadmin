//go:build integration

package mcp_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/assurrussa/goauth"
	"github.com/assurrussa/goauth/postgres"
	"github.com/assurrussa/goauth/rbac"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

const (
	confirmedRemotePath      = "/agent/remote-confirmed"
	confirmedRemotePropose   = "propose_remote_confirmed"
	confirmedRemoteStatus    = "get_remote_confirmed"
	confirmedRemoteOperation = "remote.confirmed"
	confirmedRemoteRole      = "remote-integration-confirmer"
	confirmedRemoteOther     = "mcp-other-confirmer@example.test"
	confirmedRemotePrivate   = "Private confirmed snapshot"
	confirmedRemoteApply     = "applied"
	confirmedRemoteCode      = "code"
	confirmedRemotePKCE      = "S256"
)

func confirmedRemoteAction(permission host.PermissionKey) mcp.Action {
	return mcp.Action{
		Namespace: "remote", Key: "confirmed", Version: "v1", Path: confirmedRemotePath,
		Title: "Confirm test action", Description: "Confirm an eligible record", ConfirmLabel: "Confirm",
		ProposeTool: confirmedRemotePropose, StatusTool: confirmedRemoteStatus, Permissions: []host.PermissionKey{permission},
		Parameters:   []mcp.Parameter{{Name: "record", Kind: mcp.Text, Required: true, Description: "Record to change"}},
		ResultFields: []mcp.Field{{Key: "outcome", Kind: mcp.Text, Description: "Action outcome"}},
		Normalize:    func(_ string, in map[string]json.RawMessage) (json.RawMessage, error) { return json.Marshal(in) },
		Inspect: func(
			ctx context.Context, tx mcp.ActionTx, actor host.Actor, in json.RawMessage, lock bool,
		) (mcp.ActionSnapshot, error) {
			var input struct {
				Record string `json:"record"`
			}
			if err := json.Unmarshal(in, &input); err != nil {
				return mcp.ActionSnapshot{}, err
			}
			query := `SELECT revision::text FROM remote_confirmed_fixture WHERE id=$1 AND owner=$2`
			if lock {
				query += " FOR UPDATE"
			}
			snapshot := mcp.ActionSnapshot{RecordID: input.Record}
			err := tx.QueryRow(ctx, query, input.Record, actor.SubjectID).Scan(&snapshot.Revision)
			if errors.Is(err, pgx.ErrNoRows) {
				return mcp.ActionSnapshot{}, mcp.ErrActionNotFound
			}
			snapshot.Fields = []mcp.ReviewField{{Label: "Private summary", Value: confirmedRemotePrivate}}
			snapshot.Changes = []mcp.ReviewChange{{Label: "State", Before: "Pending", After: "Applied"}}
			return snapshot, err
		},
		Apply: func(
			ctx context.Context, tx mcp.ActionTx, _ host.Actor, _ json.RawMessage, s mcp.ActionSnapshot, _ string,
		) (map[string]string, error) {
			_, err := tx.Exec(ctx, `UPDATE remote_confirmed_fixture SET revision=revision+1 WHERE id=$1`, s.RecordID)
			return map[string]string{"outcome": confirmedRemoteApply}, err
		},
	}
}

func newConfirmedRemoteClient(t *testing.T) (client remoteIntegrationClient, password, otherPassword string) {
	t.Helper()
	catalog, err := mcp.NewCatalog(resourcesOrigin)
	require.NoError(t, err)
	permission := host.NewPermissionKey("fixture", host.PermissionActionUpdate)
	action, err := mcp.ConfirmedModule(mcp.Config{Origin: resourcesOrigin, Catalog: catalog}, confirmedRemoteAction(permission))
	require.NoError(t, err)
	catalogModule, err := catalog.Module()
	require.NoError(t, err)
	remote, err := mcp.RemoteModule(mcp.RemoteConfig{
		Catalog: catalog, HMACKey: []byte(strings.Repeat("j", 32)),
		Clients: []mcp.RemoteClient{{ID: remoteTestClient, RedirectURI: remoteTestCallback}},
	})
	require.NoError(t, err)
	runtime, owner, password := newReadOnlyResourcesRuntime(t, remote, catalogModule, action)
	ctx := t.Context()
	roles, err := runtime.Auth.Runtime().RBAC(nil)
	require.NoError(t, err)
	key := rbac.PermissionKey(permission.String())
	_, err = roles.UpsertPermission(ctx, rbac.Permission{Key: key})
	require.NoError(t, err)
	_, err = roles.CreateRole(ctx, rbac.Role{Slug: confirmedRemoteRole, Name: confirmedRemoteRole}, []rbac.PermissionKey{key})
	require.NoError(t, err)
	require.NoError(t, roles.AssignRole(ctx, owner, confirmedRemoteRole))

	otherPassword = "Q8!McpConfirmer_" + uuid.NewString()
	account, err := runtime.Auth.Runtime().ProvisionTrustedLocalAccount(ctx, goauth.RegisterRequest{
		Email: confirmedRemoteOther, Password: otherPassword,
	})
	require.NoError(t, err)
	require.NoError(t, roles.AssignRole(ctx, account.Subject.ID, confirmedRemoteRole))
	db, err := runtime.Auth.Runtime().SQLExecutor(ctx)
	require.NoError(t, err)
	const admin = `INSERT INTO administrations (subject_id,uuid) VALUES ($1,$2)`
	_, err = db.ExecContext(ctx, admin, account.Subject.ID, uuid.New())
	require.NoError(t, err)
	const create = `CREATE TABLE remote_confirmed_fixture (
		id text PRIMARY KEY, owner uuid NOT NULL, revision int NOT NULL DEFAULT 1)`
	_, err = db.ExecContext(ctx, create)
	require.NoError(t, err)
	const insert = `INSERT INTO remote_confirmed_fixture (id,owner)
		VALUES ('owned',$1),('transferred',$1),('revoked',$1),('restricted',$1)`
	_, err = db.ExecContext(ctx, insert, owner)
	require.NoError(t, err)
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return remoteIntegrationClient{t: t, runtime: runtime, jar: jar}, password, otherPassword
}

func confirmedRemoteToken(t *testing.T, client remoteIntegrationClient, checkReadOnly bool) remoteIntegrationTokens {
	t.Helper()
	digest := sha256.Sum256([]byte(remoteTestVerifier))
	query := url.Values{
		remoteTestParamClient: {remoteTestClient}, remoteTestParamURI: {remoteTestCallback}, "response_type": {confirmedRemoteCode},
		remoteTestParamResource: {resourcesOrigin + remoteTestResourcePath}, remoteTestParamScope: {"read offline_access"},
		"state": {remoteTestState}, "code_challenge_method": {confirmedRemotePKCE},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])},
	}
	if checkReadOnly {
		page := client.browser(http.MethodGet, remoteTestAuthorize+"?"+query.Encode(), "", true)
		require.Equal(t, http.StatusOK, page.status)
		require.Contains(t, string(page.body), `"operations":[]`)
	}
	query.Set(remoteTestParamScope, "write offline_access")
	path := remoteTestAuthorize + "?" + query.Encode()
	page := client.browser(http.MethodGet, path, "", true)
	require.Equal(t, http.StatusOK, page.status, string(page.body))
	require.Contains(t, string(page.body), confirmedRemoteOperation)
	var info struct {
		Props struct {
			Intent string `json:"intent"`
		} `json:"props"`
	}
	require.NoError(t, json.Unmarshal(page.body, &info))
	decision := fmt.Sprintf(`{"intent":%q,"operations":[%q],"offline":true}`, info.Props.Intent, confirmedRemoteOperation)
	approved := client.browser(http.MethodPost, path, decision, true)
	require.Equal(t, http.StatusOK, approved.status, string(approved.body))
	var callback struct {
		Redirect string `json:"redirect"`
	}
	require.NoError(t, json.Unmarshal(approved.body, &callback))
	u, err := url.Parse(callback.Redirect)
	require.NoError(t, err)
	return client.exchange(url.Values{
		remoteTestParamGrant: {"authorization_code"}, remoteTestParamURI: {remoteTestCallback},
		confirmedRemoteCode: {u.Query().Get(confirmedRemoteCode)}, "code_verifier": {remoteTestVerifier},
	})
}

type confirmedRemoteResult struct {
	IsError bool           `json:"isError"`
	Content map[string]any `json:"structuredContent"`
}

func confirmedRemoteCall(t *testing.T, client remoteIntegrationClient, token, tool, id, record string) confirmedRemoteResult {
	t.Helper()
	args := map[string]any{"request_id": id}
	if record != "" {
		args["record"] = record
	}
	response := client.call(token, "tools/call", map[string]any{"name": tool, "arguments": args})
	require.Equal(t, http.StatusOK, response.status, string(response.body))
	var payload struct {
		Result confirmedRemoteResult `json:"result"`
		Error  any                   `json:"error"`
	}
	require.NoError(t, json.Unmarshal(response.body, &payload))
	require.Nil(t, payload.Error, string(response.body))
	return payload.Result
}

func confirmedRemoteProposeReview(t *testing.T, client remoteIntegrationClient, token, record string) (id, path string) {
	t.Helper()
	id = uuid.NewString()
	proposal := confirmedRemoteCall(t, client, token, confirmedRemotePropose, id, record)
	require.False(t, proposal.IsError, "%+v", proposal.Content)
	path = confirmedRemotePath + "/requests/" + id
	require.Equal(t, resourcesOrigin+path, proposal.Content["review_url"])
	require.Equal(t, id, proposal.Content["request_id"])
	require.Equal(t, "pending", proposal.Content["status"])
	require.NotEmpty(t, proposal.Content["expires_at"])
	return id, path
}

func confirmedReviewRequest(client remoteIntegrationClient, path string) remoteIntegrationResponse {
	request := client.newRequest(http.MethodGet, path, "")
	request.Header.Set("X-Inertia", "true")
	for _, cookie := range client.jar.Cookies(request.URL) {
		request.AddCookie(cookie)
	}
	result := client.send(request)
	client.jar.SetCookies(request.URL, (&http.Response{Header: result.header}).Cookies())
	return result
}

func confirmedDecisionRequest(client remoteIntegrationClient, path string, csrf bool) *http.Request {
	request := client.newRequest(http.MethodPost, path, `{"decision":"approve"}`)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", resourcesOrigin)
	for _, cookie := range client.jar.Cookies(request.URL) {
		request.AddCookie(cookie)
		if cookie.Name == resourcesCSRF && csrf {
			request.Header.Set("X-CSRF-Token", cookie.Value)
		}
	}
	return request
}

func TestRemoteConfirmedProposesAndOnlyFreshNativeOwnerApproves(t *testing.T) {
	client, password, otherPassword := newConfirmedRemoteClient(t)
	client.login(password)
	granted := confirmedRemoteToken(t, client, true)
	id, path := confirmedRemoteProposeReview(t, client, granted.Access, "owned")

	ctx := t.Context()
	db, err := client.runtime.Auth.Runtime().SQLExecutor(ctx)
	require.NoError(t, err)
	// Reproduce the field array persisted by v0.35.0 under the original Remote grant.
	const legacyReview = `UPDATE admin_confirmed_actions SET review_fields=$2::jsonb
		WHERE request_id=$1 AND state='pending' AND remote_grant_id IS NOT NULL`
	oldFields := `[{"label":"Private summary","value":"Private confirmed snapshot"}]`
	updated, err := db.ExecContext(ctx, legacyReview, id, oldFields)
	require.NoError(t, err)
	affected, err := updated.RowsAffected()
	require.NoError(t, err)
	require.EqualValues(t, 1, affected)

	other := client
	other.jar, err = cookiejar.New(nil)
	require.NoError(t, err)
	other.browser(http.MethodGet, remoteTestLogin, "", true)
	credentials := fmt.Sprintf(`{"email":%q,"password":%q}`, confirmedRemoteOther, otherPassword)
	login := other.browser(http.MethodPost, remoteTestLogin, credentials, true)
	require.Contains(t, []int{http.StatusFound, http.StatusSeeOther}, login.status, string(login.body))
	primed := confirmedReviewRequest(other, confirmedRemotePath+"/connect")
	require.Equal(t, http.StatusOK, primed.status, string(primed.body))
	blocked := confirmedReviewRequest(other, path)
	require.Equal(t, http.StatusNotFound, blocked.status, string(blocked.body))
	blocked = other.send(confirmedDecisionRequest(other, path, true))
	require.Equal(t, http.StatusNotFound, blocked.status, string(blocked.body))

	exited := client.browser(http.MethodDelete, "/auth/logout", "", true)
	require.Contains(t, []int{http.StatusFound, http.StatusSeeOther}, exited.status, string(exited.body))
	client.jar, err = cookiejar.New(nil)
	require.NoError(t, err)
	client.login(password)
	primed = confirmedReviewRequest(client, confirmedRemotePath+"/connect")
	require.Equal(t, http.StatusOK, primed.status, string(primed.body))
	review := confirmedReviewRequest(client, path)
	require.Equal(t, http.StatusOK, review.status, string(review.body))
	require.Contains(t, string(review.body), confirmedRemotePrivate)
	require.Contains(t, string(review.body), `"changes":[{"label":"State","before":"Pending","after":"Applied"}]`)
	blocked = client.send(confirmedDecisionRequest(client, path, false))
	require.Equal(t, 419, blocked.status, string(blocked.body))
	for range 2 {
		approved := client.send(confirmedDecisionRequest(client, path, true))
		require.Equal(t, http.StatusOK, approved.status, string(approved.body))
		require.Contains(t, string(approved.body), `"status":"succeeded"`)
	}
	// Terminal receipts have the v0.35.0 shape and remain available only
	// through the Remote grant that issued their UUID.
	const legacyReceipt = `UPDATE admin_confirmed_actions SET result='{"outcome":"applied"}'::jsonb
		WHERE request_id=$1 AND state='succeeded' AND remote_grant_id IS NOT NULL`
	updated, err = db.ExecContext(ctx, legacyReceipt, id)
	require.NoError(t, err)
	affected, err = updated.RowsAffected()
	require.NoError(t, err)
	require.EqualValues(t, 1, affected)
	receipt := confirmedRemoteCall(t, client, granted.Access, confirmedRemoteStatus, id, "")
	require.False(t, receipt.IsError, "%+v", receipt.Content)
	require.Equal(t, "succeeded", receipt.Content["status"])
	require.Equal(t, confirmedRemoteApply, receipt.Content["outcome"])
	retried := confirmedRemoteCall(t, client, granted.Access, confirmedRemotePropose, id, "owned")
	require.Equal(t, receipt, retried)
	newGrant := confirmedRemoteToken(t, client, false)
	require.True(t, confirmedRemoteCall(t, client, newGrant.Access, confirmedRemoteStatus, id, "").IsError)
	require.True(t, confirmedRemoteCall(t, client, newGrant.Access, confirmedRemotePropose, id, "owned").IsError)
	var revision int
	const recordRevision = `SELECT revision FROM remote_confirmed_fixture WHERE id='owned'`
	require.NoError(t, db.QueryRowContext(t.Context(), recordRevision).Scan(&revision))
	require.Equal(t, 2, revision)
}

func TestRemoteConfirmedDeniesTransferredRecordRoleLossAndRevokedGrant(t *testing.T) {
	client, password, _ := newConfirmedRemoteClient(t)
	client.login(password)
	granted := confirmedRemoteToken(t, client, false)
	_, transferred := confirmedRemoteProposeReview(t, client, granted.Access, "transferred")
	_, restricted := confirmedRemoteProposeReview(t, client, granted.Access, "restricted")
	_, revokedPath := confirmedRemoteProposeReview(t, client, granted.Access, "revoked")

	db, err := client.runtime.Auth.Runtime().SQLExecutor(t.Context())
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `UPDATE remote_confirmed_fixture SET owner=$1 WHERE id='transferred'`, uuid.New())
	require.NoError(t, err)
	review := confirmedReviewRequest(client, transferred)
	require.Equal(t, http.StatusOK, review.status, string(review.body))
	require.NotContains(t, string(review.body), confirmedRemotePrivate)
	require.Contains(t, string(review.body), `"status":"conflict"`)

	roles, err := client.runtime.Auth.Runtime().RBAC(nil)
	require.NoError(t, err)
	require.NoError(t, roles.SetRolePermissions(t.Context(), confirmedRemoteRole, nil))
	blocked := client.send(confirmedDecisionRequest(client, restricted, true))
	require.Equal(t, http.StatusForbidden, blocked.status, string(blocked.body))
	key := rbac.PermissionKey(host.NewPermissionKey("fixture", host.PermissionActionUpdate).String())
	require.NoError(t, roles.SetRolePermissions(t.Context(), confirmedRemoteRole, []rbac.PermissionKey{key}))

	retired := revokeDuringConfirmedRecordWait(t, client, db, revokedPath, granted.Refresh)
	require.Equal(t, http.StatusOK, retired.status, string(retired.body))
	require.Contains(t, string(retired.body), `"status":"expired"`)
	var changes int
	const count = `SELECT count(*) FROM remote_confirmed_fixture WHERE revision>1`
	require.NoError(t, db.QueryRowContext(t.Context(), count).Scan(&changes))
	require.Zero(t, changes)
}

func revokeDuringConfirmedRecordWait(
	t *testing.T, client remoteIntegrationClient, db postgres.SQLExecutor, path, refresh string,
) remoteIntegrationResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	decision := confirmedDecisionRequest(client, path, true)
	form := url.Values{remoteTestParamClient: {remoteTestClient}, "token": {refresh}}
	revokeRequest, err := http.NewRequestWithContext(
		ctx, http.MethodPost, resourcesOrigin+remoteTestRevoke, strings.NewReader(form.Encode()),
	)
	require.NoError(t, err)
	revokeRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	responded := make(chan remoteIntegrationResponse, 1)
	auth := client.runtime.Auth.Runtime()
	err = auth.InAuthTransaction(ctx, func(lockCtx context.Context) error {
		lock, err := auth.SQLExecutor(lockCtx)
		if err != nil {
			return err
		}
		if _, err := lock.ExecContext(lockCtx, `SELECT id FROM remote_confirmed_fixture WHERE id='revoked' FOR UPDATE`); err != nil {
			return err
		}
		go func() { responded <- client.send(decision) }()
		if err := waitForConfirmedRecordLock(ctx, db); err != nil {
			return err
		}
		revoke := client.send(revokeRequest)
		if revoke.status != http.StatusOK {
			return fmt.Errorf("revoke while browser waits: HTTP %d", revoke.status)
		}
		return nil
	})
	require.NoError(t, err)
	select {
	case response := <-responded:
		return response
	case <-ctx.Done():
		t.Fatal("browser decision did not complete after the product lock released")
		return remoteIntegrationResponse{}
	}
}

func waitForConfirmedRecordLock(ctx context.Context, db postgres.SQLExecutor) error {
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	const blocked = `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
		WHERE datname=current_database() AND wait_event_type='Lock'
		AND query LIKE 'SELECT revision::text FROM remote_confirmed_fixture%FOR UPDATE')`
	for {
		var waiting bool
		if err := db.QueryRowContext(ctx, blocked).Scan(&waiting); err != nil || waiting {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}
