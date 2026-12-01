//go:build integration

package mcp //nolint:testpackage // Verify remote action admission and receipts in the actual PostgreSQL transaction.

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"

	pgstorage "github.com/assurrussa/outbox/backends/pgsql/storage"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/host"
)

func TestRemoteOperationDelegatedAdmissionAndReceipt(t *testing.T) {
	pool, base := confirmedFixture(t)
	const edit, status = "edit_remote_fixture", "get_remote_fixture_edit"
	const resultKey, recordParameter = "event_id", "record"
	const operationID = "fixture.edit"
	grantID := uuid.NewString()
	base.action.ProposeTool, base.action.StatusTool = edit, status
	base.action.Description = "Edit a test record."
	op := &DelegatedOperation{
		Apply: func(ctx context.Context, tx ActionTx, actor host.Actor, input json.RawMessage, id string) (OperationResult, error) {
			grant, operation, ok := RemoteOperationGrant(ctx)
			if !ok || grant != grantID || operation != operationID {
				return OperationResult{}, errors.New("unexpected Remote upload authority")
			}
			var args struct {
				Record string `json:"record"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return OperationResult{}, err
			}
			var revision string
			if err := tx.QueryRow(ctx, `UPDATE confirmed_action_test_record SET revision=revision+1
				WHERE id=$1 AND owner=$2 RETURNING revision::text`, args.Record, actor.AdminID).Scan(&revision); err != nil {
				return OperationResult{}, err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO confirmed_action_test_event VALUES ($1,$2)", id, args.Record); err != nil {
				return OperationResult{}, err
			}
			return OperationResult{RecordID: args.Record, Revision: revision, Fields: map[string]string{resultKey: id}}, nil
		},
		AuthorizeReceipt: func(ctx context.Context, tx ActionTx, actor host.Actor, record string) error {
			var found bool
			const query = "SELECT true FROM confirmed_action_test_record WHERE id=$1 AND owner=$2"
			return tx.QueryRow(ctx, query, record, actor.AdminID).Scan(&found)
		},
	}
	var innerDenied atomic.Bool
	innerDenied.Store(true)
	var outerChecks, innerChecks atomic.Int32
	admit := func(ctx context.Context) error {
		if pgstorage.GetTx(ctx) == nil {
			outerChecks.Add(1)
			return nil
		}
		innerChecks.Add(1)
		if innerDenied.Load() {
			return host.ErrReadSessionDenied
		}
		return nil
	}
	server := remoteOperationTestServer()
	require.NoError(t, addRemoteOperationTools(server, &catalogEntry{
		operation: OperationDescriptor{ID: operationID, Policy: PolicyDelegated},
		handler:   &actionHandler{action: base.action, store: base, delegated: op},
	}, confirmedActor, admit, grantID))
	client := remoteOperationTestConnect(t, server)
	id := uuid.NewString()
	command := map[string]any{fieldRequestID: id, recordParameter: "r1"}
	res, output := callRemoteOperation(t, client, edit, command)
	require.True(t, res.IsError)
	require.Contains(t, output, `"error":"denied"`)
	require.Contains(t, output, id)

	innerDenied.Store(false)
	res, output = callRemoteOperation(t, client, status, map[string]any{fieldRequestID: id})
	require.True(t, res.IsError)
	require.Contains(t, output, `"error":"outcome_unknown"`)
	for _, name := range []string{edit, edit, status} {
		args := command
		if name == status {
			args = map[string]any{fieldRequestID: id}
		}
		res, output = callRemoteOperation(t, client, name, args)
		require.False(t, res.IsError, output)
		require.Contains(t, output, `"status":"succeeded"`)
		require.Contains(t, output, `"event_id":"`+id+`"`)
	}
	require.EqualValues(t, 5, outerChecks.Load())
	require.EqualValues(t, 5, innerChecks.Load())
	var effects, receipts int
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM confirmed_action_test_event),
		(SELECT count(*) FROM admin_delegated_receipts)`).Scan(&effects, &receipts))
	require.Equal(t, 1, effects)
	require.Equal(t, 1, receipts)
}
