//go:build integration

package mcp //nolint:testpackage // Exercise exact private storage boundaries against PostgreSQL.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/host"
)

func TestRemoteConfirmedStoreIsolatesSharedUUID(t *testing.T) {
	pool, native := confirmedFixture(t)
	native.action.Key = strings.Repeat("x", 100)
	ctx := t.Context()
	actor := host.Actor{AdminID: confirmedActor.AdminID, SubjectID: uuid.NewString()}
	other := host.Actor{AdminID: actor.AdminID, SubjectID: uuid.NewString()}
	remote, browser := native.withTransport(actionRemote), native.withTransport(actionBrowserReview)
	remoteProposal := confirmedProposal(t, "r1")
	remoteProposal.RemoteGrantID = uuid.New()
	remoteProposal.BindingID = remoteProposal.RemoteGrantID.String()
	nativeProposal := confirmedProposal(t, "r1")
	nativeProposal.RequestID = remoteProposal.RequestID
	req, err := remote.propose(ctx, actor, remoteProposal, confirmedAuthorize)
	require.NoError(t, err)
	require.Equal(t, remoteProposal.RemoteGrantID, req.RemoteGrantID)
	require.Equal(t, actor.SubjectID, req.remoteSubject)
	require.Equal(t, actionPending, req.State)
	_, err = remote.propose(ctx, actor, remoteProposal, confirmedAuthorize)
	require.NoError(t, err)
	_, err = native.propose(ctx, actor, nativeProposal, confirmedAuthorize)
	require.ErrorIs(t, err, errActionUnknown)
	_, err = native.status(ctx, actor, req.RequestID)
	require.ErrorIs(t, err, errActionNotFound)
	_, err = native.expire(ctx, actor, req.RequestID)
	require.ErrorIs(t, err, errActionNotFound)
	require.NoError(t, native.expireBindings(ctx, []actionGrant{{actor: actor, id: remoteProposal.BindingID}}))
	_, err = browser.status(ctx, other, req.RequestID)
	require.ErrorIs(t, err, errActionNotFound)
	const approve = true
	authority := func(context.Context, ActionTx, actionRequest) error { return nil }
	_, err = browser.decide(ctx, other, req.RequestID, approve, authority, nil)
	require.ErrorIs(t, err, errActionNotFound)
	admit := func(context.Context) error { return nil }
	anotherGrant := remoteGrant{ID: uuid.New(), Actor: actor}
	_, err = remote.remoteStatus(ctx, anotherGrant, req.RequestID, admit)
	require.ErrorIs(t, err, errActionUnknown)
	terminal, err := browser.decide(ctx, actor, req.RequestID, approve, authority, nil)
	require.NoError(t, err)
	require.Equal(t, actionSucceeded, terminal.State)
	require.Empty(t, terminal.BindingID)
	require.Equal(t, remoteProposal.RemoteGrantID, terminal.RemoteGrantID)
	require.Equal(t, actor.SubjectID, terminal.remoteSubject)
	// A native-only older binary reads the raw stored key without the binding columns.
	var storedKey string
	const loadKey = `SELECT action_key FROM admin_confirmed_actions WHERE namespace=$1 AND actor_admin_id=$2 AND request_id=$3`
	require.NoError(t, pool.QueryRow(ctx, loadKey, native.action.Namespace, actor.AdminID, req.RequestID).Scan(&storedKey))
	require.Equal(t, remoteConfirmedStorageKey(native.action.Key), storedKey)
	require.NotEqual(t, native.action.Key, storedKey)
	_, err = native.status(ctx, actor, req.RequestID)
	require.ErrorIs(t, err, errActionNotFound)
	_, err = browser.decide(ctx, other, req.RequestID, approve, authority, nil)
	require.ErrorIs(t, err, errActionNotFound)
	_, err = remote.remoteStatus(ctx, anotherGrant, req.RequestID, admit)
	require.ErrorIs(t, err, errActionUnknown)
	otherGrantProposal := remoteProposal
	otherGrantProposal.RemoteGrantID = anotherGrant.ID
	otherGrantProposal.BindingID = anotherGrant.ID.String()
	_, err = remote.propose(ctx, actor, otherGrantProposal, confirmedAuthorize)
	require.ErrorIs(t, err, errActionUnknown)
	receipt, err := remote.remoteStatus(ctx, remoteGrant{ID: terminal.RemoteGrantID, Actor: actor}, req.RequestID, admit)
	require.NoError(t, err)
	require.Equal(t, terminal, receipt)
	_, err = browser.decide(ctx, actor, req.RequestID, approve, authority, nil)
	require.NoError(t, err)
	var events int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM confirmed_action_test_event").Scan(&events))
	require.Equal(t, 1, events)
}

func TestRemoteConfirmedStoreExpiresOnFinalAdmissionAndRollsBack(t *testing.T) {
	pool, native := confirmedFixture(t)
	ctx := t.Context()
	actor := host.Actor{AdminID: confirmedActor.AdminID, SubjectID: uuid.NewString()}
	remote, browser := native.withTransport(actionRemote), native.withTransport(actionBrowserReview)
	proposal := confirmedProposal(t, "r1")
	proposal.RemoteGrantID = uuid.New()
	proposal.BindingID = proposal.RemoteGrantID.String()
	_, err := remote.propose(ctx, actor, proposal, confirmedAuthorize)
	require.NoError(t, err)
	terminal, err := browser.decide(ctx, actor, proposal.RequestID, true,
		func(context.Context, ActionTx, actionRequest) error { return nil },
		func(context.Context) (time.Time, error) { return time.Time{}, errActionExpired },
	)
	require.NoError(t, err)
	require.Equal(t, actionExpired, terminal.State)
	var revision, events int
	const counts = `SELECT revision,(SELECT count(*) FROM confirmed_action_test_event)
		FROM confirmed_action_test_record WHERE id='r1'`
	require.NoError(t, pool.QueryRow(ctx, counts).Scan(&revision, &events))
	require.Equal(t, 1, revision)
	require.Zero(t, events)
}
