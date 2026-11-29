package mcp //nolint:testpackage // Exercise the transport boundary for ambiguous write responses.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testActionUUID = "00000000-0000-4000-8000-000000000001"

func TestStatusKeepsOriginalUUIDWhenAuthorizationIsUnavailable(t *testing.T) {
	const path = "/agent/archive"
	const statusTool = "get_archive_request"
	in := map[string]json.RawMessage{fieldRequestID: json.RawMessage(`"` + testActionUUID + `"`)}
	for _, route := range []string{routePair, routeToken} {
		t.Run(route, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, path+"/"+route, r.URL.Path)
				w.WriteHeader(http.StatusServiceUnavailable)
			}))
			t.Cleanup(server.Close)
			g, err := newGateway(server.URL, path)
			require.NoError(t, err)
			if route == routeToken {
				g.pending, g.validUntil = gatewayPairing{DeviceSecret: "fixture"}, time.Now().Add(time.Minute)
			}
			_, problem := g.actionCall(t.Context(), fieldStatus, in, &actionDescription{Status: statusTool})
			require.NotNil(t, problem)
			require.Equal(t, "outcome_unknown", problem.Error)
			meta := toolRecovery{statusTool: statusTool}.steps(in, nil, problem)
			require.Equal(t, routingStep{Kind: stepStatus, Tool: statusTool, RequestID: testActionUUID}, meta.NextAction)
		})
	}
}

func TestActionClientUsesOnlyOriginalReceipt(t *testing.T) {
	const id = testActionUUID
	const archiveField = "archive_ref"
	const sequenceField = "sequence"
	replies := make(chan map[string]any, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/agent/archive/status", r.URL.Path)
		assert.Equal(t, "Bearer fixture", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		assert.NoError(t, json.NewEncoder(w).Encode(<-replies))
	}))
	t.Cleanup(server.Close)
	g, err := newGateway(server.URL, "/agent/archive")
	require.NoError(t, err)
	g.token, g.validUntil = "fixture", time.Now().Add(time.Minute)
	in := map[string]json.RawMessage{fieldRequestID: json.RawMessage(`"` + id + `"`)}
	action := &actionDescription{
		Version: "v2", Fields: []Field{{Key: archiveField, Kind: Text}},
		PreviousFields: map[string][]Field{"v1": {{Key: sequenceField, Kind: PositiveID}, {Key: "note", Kind: Text, Nullable: true}}},
	}
	replies <- map[string]any{
		fieldRequestID: id, fieldStatus: actionSucceeded, receiptSchemaKey: "v2",
		archiveField: "doc-09", "private_body": "draft",
	}
	result, problem := g.actionCall(t.Context(), fieldStatus, in, action)
	require.Nil(t, problem)
	require.Equal(t, map[string]any{fieldRequestID: id, fieldStatus: actionSucceeded, archiveField: "doc-09"}, result)
	replies <- map[string]any{fieldRequestID: id, fieldStatus: actionSucceeded, receiptSchemaKey: "v1", sequenceField: "7"}
	result, problem = g.actionCall(t.Context(), fieldStatus, in, action)
	require.Nil(t, problem)
	require.Equal(t, map[string]any{fieldRequestID: id, fieldStatus: actionSucceeded, sequenceField: "7"}, result)
	for _, schema := range []string{"v1", "v2", "future", ""} {
		replies <- map[string]any{fieldRequestID: id, fieldStatus: actionSucceeded, receiptSchemaKey: schema}
		_, problem = g.actionCall(t.Context(), fieldStatus, in, action)
		require.NotNil(t, problem)
		require.Equal(t, "outcome_unknown", problem.Error)
	}
	replies <- map[string]any{fieldRequestID: "00000000-0000-4000-8000-000000000002", fieldStatus: actionSucceeded}
	_, problem = g.actionCall(t.Context(), fieldStatus, in, action)
	require.NotNil(t, problem)
	require.Equal(t, "outcome_unknown", problem.Error)
	replies <- map[string]any{fieldRequestID: id, fieldStatus: actionPending, fieldReviewURL: "https://elsewhere.example/review"}
	_, problem = g.actionCall(t.Context(), fieldStatus, in, action)
	require.NotNil(t, problem)
	require.Equal(t, "outcome_unknown", problem.Error)
}

func TestActionReplaysTheOriginalResultSchema(t *testing.T) {
	oldFields := []Field{{Key: "archive_ref", Description: "Archive reference.", Kind: Text}}
	h := actionHandler{action: Action{
		Version: "v2", ResultFields: []Field{{Key: "event_id", Kind: PositiveID}},
		PreviousResultFields: map[string][]Field{"v1": oldFields},
	}}
	receipt := actionRequest{Version: "v1", State: actionSucceeded, Result: map[string]string{"archive_ref": "document-B"}}
	wire, err := h.wireResult(receipt)
	require.NoError(t, err)
	require.Equal(t, "v1", wire[receiptSchemaKey])
	require.Equal(t, "document-B", wire["archive_ref"])
	require.NotContains(t, wire, "event_id")

	h.action.PreviousResultFields = nil
	_, err = h.wireResult(receipt)
	require.ErrorIs(t, err, errActionUnknown)
	h.action.ResultFields = oldFields
	wire, err = h.wireResult(receipt)
	require.NoError(t, err)
	require.Equal(t, "document-B", wire["archive_ref"])
	require.Equal(t, "v2", wire[receiptSchemaKey])
	// Host fields and transport metadata occupy distinct namespaces even
	// when replaying schemas issued before receipt versioning was added.
	for _, key := range []string{"receiptLink", "receipt_schema"} {
		h.action.PreviousResultFields = map[string][]Field{"v1": {{Key: key, Kind: Text, Description: "Original host value."}}}
		require.NoError(t, validateReceiptFields(h.action.PreviousResultFields["v1"]))
		receipt.Result = map[string]string{key: "stored"}
		wire, err = h.wireResult(receipt)
		require.NoError(t, err)
		require.Equal(t, "stored", wire[key])
		require.Equal(t, "v1", wire[receiptSchemaKey])
	}
}

func TestActionExpiredGrantOffersOnlyStatusAfterNewPairing(t *testing.T) {
	const id = testActionUUID
	const archive = "/agent/archive"
	for _, pairAvailable := range []bool{true, false} {
		var proposals, pairings atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case archive + "/propose":
				proposals.Add(1)
				assert.Equal(t, "Bearer stale", r.Header.Get("Authorization"))
				w.WriteHeader(http.StatusUnauthorized)
			case archive + "/pair":
				pairings.Add(1)
				assert.Empty(t, r.Header.Get("Authorization"))
				if !pairAvailable {
					http.Error(w, "private diagnostic", http.StatusServiceUnavailable)
					return
				}
				_ = json.NewEncoder(w).Encode(gatewayPairing{
					Code: testPairingCode, DeviceSecret: "private-device",
					VerificationURL: "http://" + r.Host + archive + "/connect", ExpiresIn: 60,
				})
			default:
				t.Errorf("unexpected route %s", r.URL.Path)
			}
		}))
		t.Cleanup(server.Close)
		g, err := newGateway(server.URL, archive)
		require.NoError(t, err)
		g.token, g.validUntil = "stale", time.Now().Add(time.Minute)
		input := map[string]json.RawMessage{fieldRequestID: json.RawMessage(`"` + id + `"`)}
		a := &actionDescription{Status: "archive_status"}
		value, problem := g.actionCall(t.Context(), "propose", input, a)
		require.NotNil(t, problem)
		require.Equal(t, problemExpired, problem.Error)
		meta := (toolRecovery{statusTool: a.Status}).steps(input, value, problem)
		require.Equal(t, &routingStep{Kind: stepStatus, Tool: a.Status, RequestID: id}, meta.Resume)
		if pairAvailable {
			require.Equal(t, testPairingCode, problem.Code)
			require.Equal(t, routingStep{Kind: stepConnect, URL: server.URL + archive + "/connect"}, meta.NextAction)
		} else {
			require.Empty(t, problem.VerificationURL)
			require.Empty(t, problem.Code)
			require.Equal(t, stepStop, meta.NextAction.Kind)
		}
		require.EqualValues(t, 1, proposals.Load())
		require.EqualValues(t, 1, pairings.Load())
	}
}

func TestRoutingSchemaAndActionTransitions(t *testing.T) {
	const id = testActionUUID
	const reviewURL = "https://admin.test/review"
	const connectURL = "https://admin.test/connect"
	read := toolRecovery{readTool: "get_item"}
	action := toolRecovery{statusTool: "get_status_for_item"}
	input := map[string]json.RawMessage{fieldRequestID: json.RawMessage(`"` + id + `"`)}
	readResume := routingStep{Kind: stepRetryRead, Tool: read.readTool}
	lookup := routingStep{Kind: stepStatus, Tool: action.statusTool, RequestID: id}
	schema, err := routingSchema().Resolve(nil)
	require.NoError(t, err)
	for _, tt := range []struct {
		tool    toolRecovery
		value   any
		problem *toolProblem
		next    routingStep
		resume  *routingStep
	}{
		{read, map[string]any{fieldStatus: actionPending, fieldReviewURL: "ignore"}, nil, routingStep{Kind: stepStop}, nil},
		{
			action,
			map[string]any{fieldStatus: actionPending, fieldReviewURL: reviewURL},
			nil,
			routingStep{Kind: stepReview, URL: reviewURL},
			nil,
		},
		{action, nil, &toolProblem{Error: "outcome_unknown"}, lookup, nil},
		{
			read, nil, &toolProblem{Error: "browser_refresh_required", VerificationURL: connectURL},
			routingStep{Kind: stepRefresh, URL: connectURL},
			&readResume,
		},
		{read, nil, &toolProblem{Error: "authorization_pending"}, routingStep{Kind: stepWait}, nil},
		{action, nil, &toolProblem{Error: problemInvalidInput}, routingStep{Kind: stepCorrect}, nil},
		{action, nil, &toolProblem{Error: problemDenied}, routingStep{Kind: stepStop}, nil},
	} {
		meta := tt.tool.steps(input, tt.value, tt.problem)
		require.Equal(t, tt.next, meta.NextAction)
		require.Equal(t, tt.resume, meta.Resume)
		var decoded any
		b, err := json.Marshal(meta)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(b, &decoded))
		require.NoError(t, schema.Validate(decoded))
	}
	for _, incomplete := range []map[string]any{
		{stepKind: stepReview}, {stepKind: stepStatus, "tool": "get_item"}, {stepKind: stepRetryRead},
	} {
		require.Error(t, schema.Validate(map[string]any{"version": 1, "next_action": incomplete}))
	}
}
