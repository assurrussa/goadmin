package mcp

import (
	"context"
	"errors"
	"slices"
	"time"

	pgstore "github.com/assurrussa/outbox/backends/pgsql/storage"
	"github.com/jackc/pgx/v5"
)

func (h *actionHandler) browserStore() actionStore {
	if h.catalog != nil && h.catalog.remote != nil {
		return h.store.withTransport(actionBrowserReview)
	}
	return h.store
}

func (h *actionHandler) remoteReviewDeadline(ctx context.Context, b actionBrowser, r actionRequest) (time.Time, error) {
	tx := pgstore.GetTx(ctx)
	if tx == nil || !h.browserStore().acceptsRequest(b.actor, r) || !r.isRemote() {
		return time.Time{}, errActionNotFound
	}
	remote := h.catalog.remote
	entry := h.catalog.entries[h.action.Path]
	if entry == nil || entry.handler != h || entry.operation.Policy != PolicyConfirmed {
		return time.Time{}, errActionExpired
	}
	op, err := remoteOperationFor(entry)
	if err != nil {
		return time.Time{}, err
	}
	grant, err := remoteReviewGrant(ctx, tx, remote, b, r)
	if err != nil {
		return time.Time{}, err
	}
	if !slices.Contains(grant.Operations, op) {
		return time.Time{}, errActionExpired
	}
	if err := remote.checkRemoteOperation(ctx, tx, b.actor, entry); err != nil {
		if errors.Is(err, errRemoteGrantUnavailable) {
			return time.Time{}, errActionExpired
		}
		return time.Time{}, err
	}
	// A ended browser login cannot dispose of the proposal. The owner can
	// start a fresh native session while the original Remote grant is live.
	deadline, err := h.sessionDeadline(ctx, b.session)
	if err != nil {
		return time.Time{}, err
	}
	if grant.ExpiresAt.Before(deadline) {
		deadline = grant.ExpiresAt
	}
	return deadline, nil
}

func remoteReviewGrant(
	ctx context.Context, tx pgx.Tx, remote *remoteHandler, b actionBrowser, r actionRequest,
) (remoteGrant, error) {
	// A browser approval uses the original persisted OAuth principal. It
	// cannot substitute a different grant or obtain OAuth credentials.
	const query = `SELECT client_id FROM admin_mcp_remote_grants
		WHERE id=$1 AND issuer=$2 AND resource=$3 AND actor_admin_id=$4 AND actor_subject_id=$5`
	var clientID string
	err := tx.QueryRow(ctx, query, r.RemoteGrantID, remote.issuer, remote.resource,
		b.actor.AdminID, b.actor.SubjectID).Scan(&clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return remoteGrant{}, errActionExpired
	}
	if err != nil {
		return remoteGrant{}, err
	}
	grant, err := remote.grants.lookup(ctx, r.RemoteGrantID, remote.binding(clientID))
	if errors.Is(err, errRemoteGrantUnavailable) {
		return remoteGrant{}, errActionExpired
	}
	if err == nil && grant.Actor != b.actor {
		return remoteGrant{}, errActionExpired
	}
	return grant, err
}
