package mcp

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/assurrussa/goadmin/host"
)

func (h *actionHandler) loadBrowserReview(ctx context.Context, b actionBrowser, id string) (actionRequest, error) {
	release := func() {}
	defer func() { release() }()
	var cleanup actionGrantCleanup
	store := h.browserStore()
	request, err := store.run(ctx, func(ctx context.Context, tx pgx.Tx) (actionRequest, error) {
		r, err := store.lockReviewRequest(ctx, tx, b.actor, id)
		if err != nil {
			return actionRequest{}, err
		}
		if r.State != actionPending && !r.isRemote() {
			return r, nil
		}
		grant, err := h.nativeReviewGrant(b, r)
		if errors.Is(err, errActionExpired) {
			return store.finish(ctx, tx, r, actionExpired)
		}
		if err != nil {
			return actionRequest{}, err
		}
		current, loadErr := h.currentBrowserReview(ctx, tx, b, r)
		// The transaction and review data are acquired before the login fence,
		// matching the ordering used by confirmation. Recheck before disclosure.
		var ready bool
		ready, release = h.fences.acquire(b.id)
		if !ready {
			return actionRequest{}, errActionTransition
		}
		deadline, err := h.browserReviewDeadline(ctx, b, r, grant, &cleanup)
		return store.presentBrowserReview(ctx, tx, r, current, deadline, err, loadErr)
	})
	release()
	release = func() {}
	if expireErr := h.clearGrantCleanup(ctx, cleanup); err == nil {
		err = expireErr
	}
	return request, err
}

func (h *actionHandler) nativeReviewGrant(b actionBrowser, r actionRequest) (actionGrant, error) {
	if r.isRemote() {
		return actionGrant{}, nil
	}
	g, ok := h.bound(r.BindingID)
	if !ok {
		return actionGrant{}, errActionExpired
	}
	if g.browser != b.id || g.actor != b.actor {
		return actionGrant{}, errActionNotFound
	}
	return g, nil
}

func (h *actionHandler) currentBrowserReview(
	ctx context.Context, tx pgx.Tx, b actionBrowser, r actionRequest,
) (ActionSnapshot, error) {
	if r.State != actionPending || r.Version != h.action.Version {
		return ActionSnapshot{}, nil
	}
	if h.action.LoadReview != nil {
		return h.action.LoadReview(ctx, tx, b.actor, r.input)
	}
	return h.action.Inspect(ctx, tx, b.actor, r.input, true)
}

func (h *actionHandler) browserReviewDeadline(
	ctx context.Context, b actionBrowser, r actionRequest, grant actionGrant, cleanup *actionGrantCleanup,
) (time.Time, error) {
	if r.isRemote() {
		if r.State != actionPending {
			return h.sessionDeadline(ctx, b.session)
		}
		return h.remoteReviewDeadline(ctx, b, r)
	}
	deadline, err := h.checkGrantInTx(ctx, grant, cleanup)
	if errors.Is(err, host.ErrReadSessionEnded) || errors.Is(err, host.ErrReadSessionDenied) {
		return time.Time{}, errActionExpired
	}
	return deadline, err
}

func (s actionStore) presentBrowserReview(
	ctx context.Context, tx pgx.Tx, r actionRequest, current ActionSnapshot, deadline time.Time, authErr, loadErr error,
) (actionRequest, error) {
	if errors.Is(authErr, errActionExpired) {
		return s.finish(ctx, tx, r, actionExpired)
	}
	if authErr != nil {
		return actionRequest{}, authErr
	}
	if r.State != actionPending {
		return r, nil
	}
	now, err := actionClock(ctx, tx)
	if err != nil {
		return actionRequest{}, err
	}
	switch {
	case !now.Before(r.ExpiresAt) || !now.Before(deadline):
		return s.finish(ctx, tx, r, actionExpired)
	case loadErr != nil && !actionRecordMissing(loadErr):
		return actionRequest{}, loadErr
	case loadErr != nil || r.Snapshot.RecordID != current.RecordID || r.Snapshot.Revision != current.Revision:
		return s.finish(ctx, tx, r, actionConflict)
	}
	if err := validateBrowserReview(current.Fields); err != nil {
		return actionRequest{}, err
	}
	r.Snapshot.Fields = current.Fields
	return r, nil
}

func (s actionStore) lockReviewRequest(ctx context.Context, tx pgx.Tx, actor host.Actor, id string) (actionRequest, error) {
	// Use the decision's request lock before taking the row lock.
	const lock = "SELECT pg_try_advisory_xact_lock(hashtextextended($1, 0))"
	var locked bool
	if err := tx.QueryRow(ctx, lock, s.lockKey(actor.AdminID, id)).Scan(&locked); err != nil {
		return actionRequest{}, err
	}
	if !locked {
		return actionRequest{}, errActionUnknown
	}
	const query = selectActionRequest + " FOR UPDATE NOWAIT"
	r, err := scanActionRequest(tx.QueryRow(ctx, query, s.action.Namespace, actor.AdminID, id))
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.Code == pgLockNotAvailable {
		return actionRequest{}, errActionUnknown
	}
	if err != nil {
		return actionRequest{}, err
	}
	if !s.requestKeyMatches(r) || !s.acceptsRequest(actor, r) {
		return actionRequest{}, errActionNotFound
	}
	return r, nil
}

func validateBrowserReview(fields []ReviewField) error {
	if len(fields) == 0 || len(fields) > 32 {
		return errors.New("mcp: invalid action browser review")
	}
	for _, field := range fields {
		if !validActionText(field.Label, 200) || (field.Value != "" && !validActionText(field.Value, len(field.Value))) {
			return errors.New("mcp: invalid action browser review field")
		}
	}
	return nil
}
