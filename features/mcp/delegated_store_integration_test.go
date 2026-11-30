//go:build integration

package mcp //nolint:testpackage // Test the admission and ledger transaction under PostgreSQL.

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/host"
)

func TestMutationUUIDRemainsReservedAcrossPolicyChanges(t *testing.T) {
	pool, confirmed := confirmedFixture(t)
	var applications int
	delegated := delegatedStore{actionStore: confirmed, op: &DelegatedOperation{
		Apply: func(ctx context.Context, tx ActionTx, _ host.Actor, _ json.RawMessage, id string) (OperationResult, error) {
			applications++
			_, err := tx.Exec(ctx, "INSERT INTO confirmed_action_test_event VALUES ($1,'r1')", id)
			return OperationResult{RecordID: "r1", Revision: "1", Fields: map[string]string{"event_id": id}}, err
		},
		AuthorizeReceipt: func(context.Context, ActionTx, host.Actor, string) error { return nil },
	}}
	admit := func(context.Context) error { return nil }
	ctx := t.Context()
	fromConfirmed := confirmedProposal(t, "r1")
	_, err := confirmed.propose(ctx, confirmedActor, fromConfirmed, confirmedAuthorize)
	require.NoError(t, err)
	_, err = confirmed.decide(ctx, confirmedActor, fromConfirmed.RequestID, true, confirmedAuthorizeDecision, nil)
	require.NoError(t, err)
	_, err = delegated.execute(ctx, confirmedActor, fromConfirmed.RequestID, fromConfirmed.Input, admit)
	require.ErrorIs(t, err, errActionUnknown)
	require.Zero(t, applications)
	_, err = delegated.lookup(ctx, confirmedActor, fromConfirmed.RequestID, admit)
	require.ErrorIs(t, err, errActionUnknown)
	r, err := confirmed.propose(ctx, confirmedActor, fromConfirmed, confirmedAuthorize)
	require.NoError(t, err)
	require.Equal(t, actionSucceeded, r.State)

	fromDelegated := confirmedProposal(t, "r1")
	_, err = delegated.execute(ctx, confirmedActor, fromDelegated.RequestID, fromDelegated.Input, admit)
	require.NoError(t, err)
	require.Equal(t, 1, applications)
	_, err = confirmed.propose(ctx, confirmedActor, fromDelegated, confirmedAuthorize)
	require.ErrorIs(t, err, errActionUnknown)
	_, err = confirmed.status(ctx, confirmedActor, fromDelegated.RequestID)
	require.ErrorIs(t, err, errActionUnknown)
	r, err = delegated.lookup(ctx, confirmedActor, fromDelegated.RequestID, admit)
	require.NoError(t, err)
	require.Equal(t, actionSucceeded, r.State)
	var effects int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM confirmed_action_test_event").Scan(&effects))
	require.Equal(t, 2, effects)
}

func TestDelegatedLostCommitAndConcurrentReplay(t *testing.T) {
	pool, base := confirmedFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var revoked atomic.Bool
	admit := func(context.Context) error {
		if revoked.Load() {
			return host.ErrReadSessionDenied
		}
		return nil
	}
	entered, release := make(chan struct{}), make(chan struct{})
	releaseApply := sync.OnceFunc(func() { close(release) })
	defer releaseApply()
	operation := &DelegatedOperation{
		Apply: func(ctx context.Context, tx ActionTx, actor host.Actor, _ json.RawMessage, id string) (OperationResult, error) {
			var revision string
			err := tx.QueryRow(ctx, `UPDATE confirmed_action_test_record SET revision=revision+1
				WHERE owner=$1 AND id='r1' AND revision=1 RETURNING revision::text`, actor.AdminID).Scan(&revision)
			if err != nil {
				return OperationResult{}, err
			}
			_, err = tx.Exec(ctx, "INSERT INTO confirmed_action_test_event VALUES ($1,'r1')", id)
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
				return OperationResult{}, ctx.Err()
			}
			return OperationResult{RecordID: "r1", Revision: revision, Fields: map[string]string{"event_id": id}}, err
		},
		AuthorizeReceipt: func(ctx context.Context, tx ActionTx, actor host.Actor, record string) error {
			var found bool
			return tx.QueryRow(ctx, "SELECT true FROM confirmed_action_test_record WHERE owner=$1 AND id=$2", actor.AdminID, record).Scan(&found)
		},
	}
	store := delegatedStore{actionStore: base, op: operation}
	lost := store
	lost.tx = lostCommitReply{base.tx}
	p := confirmedProposal(t, "r1")
	_, err := store.lookup(ctx, confirmedActor, p.RequestID, admit)
	require.ErrorIs(t, err, errActionUnknown)
	finished := make(chan error, 1)
	go func() {
		_, err := lost.execute(ctx, confirmedActor, p.RequestID, p.Input, admit)
		finished <- err
	}()
	select {
	case <-entered:
	case err := <-finished:
		t.Fatalf("write failed before applying: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	_, err = store.lookup(ctx, confirmedActor, p.RequestID, admit)
	require.ErrorIs(t, err, errActionUnknown)
	second := make(chan error, 1)
	go func() {
		_, err := store.execute(ctx, confirmedActor, p.RequestID, p.Input, admit)
		second <- err
	}()
	revoked.Store(true)
	releaseApply()
	require.ErrorIs(t, <-finished, errActionUnknown)
	require.ErrorIs(t, <-second, host.ErrReadSessionDenied)
	_, err = store.lookup(ctx, confirmedActor, p.RequestID, admit)
	require.ErrorIs(t, err, host.ErrReadSessionDenied)
	revoked.Store(false)
	r, err := store.lookup(ctx, confirmedActor, p.RequestID, admit)
	require.NoError(t, err)
	require.Equal(t, actionSucceeded, r.State)
	require.Equal(t, p.RequestID, r.Result["event_id"])
	replayed, err := store.execute(ctx, confirmedActor, p.RequestID, p.Input, admit)
	require.NoError(t, err)
	require.Equal(t, r.Result, replayed.Result)
	_, err = store.execute(ctx, confirmedActor, p.RequestID, confirmedProposal(t, "r2").Input, admit)
	require.ErrorIs(t, err, errActionConflict)
	other := confirmedActor
	other.SubjectID = "another-subject"
	_, err = store.lookup(ctx, other, p.RequestID, admit)
	require.ErrorIs(t, err, errActionUnknown)
	operation.AuthorizeReceipt = func(context.Context, ActionTx, host.Actor, string) error { return pgx.ErrNoRows }
	_, err = store.lookup(ctx, confirmedActor, p.RequestID, admit)
	require.ErrorIs(t, err, errActionUnknown)
	_, err = store.execute(ctx, confirmedActor, p.RequestID, p.Input, admit)
	require.ErrorIs(t, err, pgx.ErrNoRows)
	var events, receipts int
	require.NoError(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM confirmed_action_test_event),
		(SELECT count(*) FROM admin_delegated_receipts)`).Scan(&events, &receipts))
	require.Equal(t, 1, events)
	require.Equal(t, 1, receipts)

	// A later handler failure after its first domain write rolls back that write.
	failed := errors.New("audit failed")
	operation.Apply = func(ctx context.Context, tx ActionTx, _ host.Actor, _ json.RawMessage, _ string) (OperationResult, error) {
		_, err := tx.Exec(ctx, "UPDATE confirmed_action_test_record SET revision=revision+1 WHERE id='r2'")
		if err != nil {
			return OperationResult{}, err
		}
		return OperationResult{}, failed
	}
	p = confirmedProposal(t, "r2")
	_, err = store.execute(ctx, confirmedActor, p.RequestID, p.Input, admit)
	require.ErrorIs(t, err, failed)
	_, err = store.lookup(ctx, confirmedActor, p.RequestID, admit)
	require.ErrorIs(t, err, errActionUnknown)
	var revision int
	require.NoError(t, pool.QueryRow(ctx, "SELECT revision FROM confirmed_action_test_record WHERE id='r2'").Scan(&revision))
	require.Equal(t, 1, revision)
}
