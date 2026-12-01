package mcp //nolint:testpackage // Exercise the protocol DTOs and registry over a real SDK connection.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/host"
)

const delegatedTestExecute = "edit_draft"

func TestReadOperationRequiresAnIndependentToolAndPath(t *testing.T) {
	c, err := NewCatalog("https://admin.example.test")
	require.NoError(t, err)
	cfg := Config{Catalog: c, Origin: "https://admin.example.test", CatalogOwnerModule: testReadingsOwner}
	r := testResource()
	_, err = Adapter(cfg, r)
	require.NoError(t, err)
	require.False(t, c.isProtected(r.Path))
	op := ReadOperation{
		Namespace: "readings", Key: "lookup", Group: "Readings", Scope: "Own readings", Version: "v2",
		Resource: r,
	}
	_, err = op.Adapter(cfg)
	require.Error(t, err)
	op.Resource.Path = "/agent/detail-only"
	detail := *op.Resource.Detail
	detail.ToolName = "detail_only"
	op.Resource.Detail, op.Resource.Search = &detail, nil
	_, err = op.Adapter(cfg)
	require.NoError(t, err)
	require.True(t, c.isProtected(op.Resource.Path))
	registered := c.entries[op.Resource.Path].operation
	require.Equal(t, "readings.lookup", registered.ID)
	require.Equal(t, PolicyRead, registered.Policy)
	require.NotEqual(t, c.entries[r.Path].operation.ID, registered.ID)
	require.Len(t, c.entries[op.Resource.Path].tools, 1)
}

func TestDelegatedConsentAndPolicySnapshots(t *testing.T) {
	c, err := NewCatalog("https://admin.example.test")
	require.NoError(t, err)
	op := DelegatedOperation{
		Namespace: "products", Key: "editDraft", Group: "Products", Version: "v1", Path: "/agent/edit-draft",
		Title: "Edit draft", Description: "Edit a draft product", Scope: "Own products",
		ExecuteTool: delegatedTestExecute, StatusTool: "edit_status",
		Permissions: []host.PermissionKey{host.NewPermissionKey("products", "update")},
		Normalize:   func(_ string, in map[string]json.RawMessage) (json.RawMessage, error) { return json.Marshal(in) },
		Apply: func(context.Context, ActionTx, host.Actor, json.RawMessage, string) (OperationResult, error) {
			return OperationResult{}, nil
		},
		AuthorizeReceipt: func(context.Context, ActionTx, host.Actor, string) error { return nil },
	}
	cfg := Config{Catalog: c, Origin: "https://admin.example.test"}
	_, err = DelegatedModule(cfg, op)
	require.NoError(t, err)
	d := c.entries[op.Path].operation
	require.Equal(t, "products.editDraft", d.ID)
	require.Equal(t, PolicyDelegated, d.Policy)
	paths := []string{op.Path}
	require.False(t, c.acceptsDelegatedConsent(paths, nil))
	require.False(t, c.acceptsDelegatedConsent(paths, []string{d.ID, d.ID}))
	require.False(t, c.acceptsDelegatedConsent(nil, []string{d.ID}))
	require.True(t, c.acceptsDelegatedConsent(paths, []string{d.ID}))
	h := &actionHandler{delegated: &op, action: Action{Path: op.Path}, catalog: c}
	require.True(t, h.acceptsGrant(d))
	for _, policy := range []OperationPolicy{"", PolicyRead, PolicyConfirmed} {
		old := d
		old.Policy = policy
		require.False(t, h.acceptsGrant(old))
	}
	old := d
	old.Version = "other"
	require.False(t, h.acceptsGrant(old))
	op.AuthorizeReceipt = nil
	_, err = DelegatedModule(cfg, op)
	require.Error(t, err)
}

func TestDelegatedAdmissionRechecksEvictedBearer(t *testing.T) {
	store, owner, key, private, _ := shiftTestStore(t)
	d := OperationDescriptor{ID: "draft.edit", Policy: PolicyDelegated}
	shift := approveShiftForTest(t, store, owner, key, []string{testShiftAction},
		map[string]*shiftGrant{testShiftAction: {operation: d}})
	first := shiftBearerForTest(t, store, private, shift.ShiftID, testShiftAction)
	admitted, ok := store.actionBearer(testShiftAction, first.Token)
	require.True(t, ok)
	require.True(t, store.admitsBearer(testShiftAction, admitted, d))
	for range shiftMaxAccessTokens {
		shiftBearerForTest(t, store, private, shift.ShiftID, testShiftAction)
	}
	_, grantStillActive := store.actionBound(testShiftAction, admitted.id)
	require.True(t, grantStillActive)
	require.False(t, store.admitsBearer(testShiftAction, admitted, d))
}

func TestDelegatedRecoveryPreservesOperatorActionAndOriginalUUID(t *testing.T) {
	const bootstrap = "goadmin_connect_test"
	const url = "https://admin.example.test/agent-connections/shift"
	recovery := toolRecovery{statusTool: "draft_status"}
	args := map[string]json.RawMessage{fieldRequestID: json.RawMessage(`"` + testActionUUID + `"`)}
	for _, tc := range []struct {
		problem toolProblem
		step    routingStep
	}{
		{toolProblem{Error: problemExpired, Code: "AAAAA-BBBBB", VerificationURL: url}, routingStep{Kind: stepConnect, URL: url}},
		{toolProblem{Error: "authorization_pending"}, routingStep{Kind: stepWait}},
		{toolProblem{Error: problemBrowserRefreshRequired, VerificationURL: url}, routingStep{Kind: stepRefresh, URL: url}},
	} {
		t.Run(tc.problem.Error, func(t *testing.T) {
			tc.problem.connectTool = bootstrap
			result := recovery.steps(args, nil, &tc.problem)
			require.Equal(t, tc.step, result.NextAction)
			require.Equal(t, bootstrap, result.ReconnectTool)
			require.Equal(t, &routingStep{Kind: stepStatus, Tool: "draft_status", RequestID: testActionUUID}, result.Resume)
		})
	}
}

func TestDelegatedStdioDiscoversProtectedSchemaAndRecoversUUID(t *testing.T) {
	const path = "/agent/draft"
	const bearer = "delegated-list-test-token"
	const statusTool = "draft_status"
	var writes atomic.Int32
	var denied atomic.Bool
	var offline atomic.Bool
	var refreshDescription atomic.Bool
	var expireStatus atomic.Bool
	var holdDescription atomic.Bool
	started, release := make(chan struct{}), make(chan struct{})
	releaseDescription := sync.OnceFunc(func() { close(release) })
	defer releaseDescription()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == shiftDevicePath+"/challenge" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		assert.Equal(t, "Bearer "+bearer, r.Header.Get("Authorization"))
		if denied.Load() {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case path + "/describe":
			if refreshDescription.Load() {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]string{fieldError: problemBrowserRefreshRequired})
				return
			}
			if offline.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			if holdDescription.Load() {
				close(started)
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
			}
			_ = json.NewEncoder(w).Encode(description{
				Version: 3, Name: delegatedTestExecute, Description: "Edit own draft",
				Action: &actionDescription{Policy: PolicyDelegated, Version: "v1", Propose: delegatedTestExecute, Status: statusTool},
			})
		case path + "/execute":
			writes.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		case path + "/status":
			if expireStatus.Load() {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if writes.Load() == 0 {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{
				fieldRequestID: testActionUUID, fieldStatus: actionSucceeded, receiptSchemaKey: "v1",
			})
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(origin.Close)
	g, err := newGateway(origin.URL, path)
	require.NoError(t, err)
	g.shift = newShiftClient(g, []string{path}, shiftKeychain{}, io.Discard)
	until := time.Now().Add(time.Minute)
	g.shift.saved = savedShift{ID: "test-shift", ExpiresAt: until, Granted: 1}
	g.shift.tokens[path] = shiftClientToken{value: bearer, until: until}
	srv := sdk.NewServer(&sdk.Implementation{Name: "admin", Version: "1"}, nil)
	d := protectedDescription(path)
	registry := newProtectedRegistry(srv, map[string]string{d.Name: path})
	registry.add(g, d)
	serverSide, clientSide := sdk.NewInMemoryTransports()
	sess, err := srv.Connect(t.Context(), serverSide, nil)
	require.NoError(t, err)
	defer sess.Close()
	client := sdk.NewClient(&sdk.Implementation{Name: "delegation-test-client", Version: "1"}, nil)
	api, err := client.Connect(t.Context(), clientSide, nil)
	require.NoError(t, err)
	defer api.Close()
	list := func() []string {
		t.Helper()
		tools, err := api.ListTools(t.Context(), nil)
		require.NoError(t, err)
		names := make([]string, 0, len(tools.Tools))
		for _, tool := range tools.Tools {
			names = append(names, tool.Name)
		}
		return names
	}
	call := func(tool string, input map[string]string) string {
		t.Helper()
		result, err := api.CallTool(t.Context(), &sdk.CallToolParams{Name: tool, Arguments: input})
		require.NoError(t, err)
		out, err := json.Marshal(result.StructuredContent)
		require.NoError(t, err)
		return string(out)
	}
	require.Equal(t, []string{d.Name}, list())
	refreshDescription.Store(true)
	refresh := call(d.Name, map[string]string{})
	require.Contains(t, refresh, problemBrowserRefreshRequired)
	require.Contains(t, refresh, stepRefresh)
	require.Contains(t, refresh, origin.URL+catalogPath)
	refreshDescription.Store(false)
	require.Contains(t, call(d.Name, map[string]string{}), "connected")
	require.ElementsMatch(t, []string{d.Name, delegatedTestExecute, statusTool}, list())
	denied.Store(true)
	require.Equal(t, []string{d.Name}, list(), "a fresh list must observe revocation before any protected call")
	denied.Store(false)
	require.Equal(t, []string{d.Name}, list(), "listing must not re-install hidden schemas")
	require.Contains(t, call(d.Name, map[string]string{}), "connected")
	offline.Store(true)
	require.Equal(t, []string{d.Name}, list(), "an unavailable authorization check must hide protected schemas")
	offline.Store(false)
	require.Contains(t, call(d.Name, map[string]string{}), "connected")
	input := map[string]string{fieldRequestID: testActionUUID}
	require.Contains(t, call(statusTool, input), "outcome_unknown")
	failed := call(delegatedTestExecute, input)
	require.Contains(t, failed, "outcome_unknown")
	require.Contains(t, failed, testActionUUID)
	require.Contains(t, failed, statusTool)
	require.Contains(t, call(statusTool, input), actionSucceeded)
	require.EqualValues(t, 1, writes.Load())

	assertReconnect := func(payload, problem string) {
		t.Helper()
		var result struct {
			Error   string          `json:"error"`
			Routing routingMetadata `json:"$goadmin"`
		}
		require.NoError(t, json.Unmarshal([]byte(payload), &result))
		require.Equal(t, problem, result.Error)
		require.Equal(t, routingStep{Kind: stepReconnect, Tool: d.Name}, result.Routing.NextAction)
		require.Equal(t, &routingStep{Kind: stepStatus, Tool: statusTool, RequestID: testActionUUID}, result.Routing.Resume)
		require.Equal(t, []string{d.Name}, list())
	}
	setBearer := func(until time.Time) {
		g.shift.mu.Lock()
		g.shift.tokens[path] = shiftClientToken{value: bearer, until: until}
		g.shift.mu.Unlock()
	}
	expireStatus.Store(true)
	assertReconnect(call(statusTool, input), problemExpired)
	expireStatus.Store(false)
	setBearer(until)
	require.Contains(t, call(d.Name, map[string]string{}), "connected")
	setBearer(time.Now())
	assertReconnect(call(statusTool, input), problemOutcomeUnknown)
	setBearer(until)
	require.Contains(t, call(d.Name, map[string]string{}), "connected")
	require.Contains(t, call(statusTool, input), actionSucceeded)
	require.EqualValues(t, 1, writes.Load())

	holdDescription.Store(true)
	stale := make(chan *sdk.CallToolResult, 1)
	go func() {
		value, _ := api.CallTool(t.Context(), &sdk.CallToolParams{Name: d.Name, Arguments: map[string]string{}})
		stale <- value
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("private description did not start")
	}
	denied.Store(true)
	failed = call(statusTool, input)
	require.Contains(t, failed, "outcome_unknown")
	require.Contains(t, failed, `"next_action":{"kind":"stop"}`)
	require.Contains(t, failed, testActionUUID)
	releaseDescription()
	afterDenial := <-stale
	require.NotNil(t, afterDenial)
	require.True(t, afterDenial.IsError)
	require.Equal(t, []string{d.Name}, list())
	denied.Store(false)
	holdDescription.Store(false)
	require.Contains(t, call(d.Name, map[string]string{}), "connected")
	setBearer(time.Now())
	require.Equal(t, []string{d.Name}, list(), "listing with an expired bearer must not renew or start pairing")
}
