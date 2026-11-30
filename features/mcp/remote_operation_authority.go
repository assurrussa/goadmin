package mcp

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/assurrussa/goadmin/host"
)

type remoteOperationKey struct{}

type remoteOperationAuthority struct {
	grantID, operationID string
}

// RemoteOperationGrant identifies the acknowledged Remote grant during an
// authorized delegated invocation. Use it to bind a separate handoff or
// receipt. The identifiers alone do not authorize another request.
func RemoteOperationGrant(ctx context.Context) (grantID, operationID string, ok bool) {
	if ctx == nil {
		return "", "", false
	}
	authority, ok := ctx.Value(remoteOperationKey{}).(remoteOperationAuthority)
	return authority.grantID, authority.operationID, ok && authority.grantID != "" && authority.operationID != ""
}

// RequireRemoteOperationGrant verifies the original grant, exact authenticated
// actor, pinned operation and current host permissions. An existing transaction
// retains the authorization locks until its mutation ends.
func (c *Catalog) RequireRemoteOperationGrant(ctx context.Context, actor host.Actor, grantID, operationID string) error {
	id, err := uuid.Parse(grantID)
	if ctx == nil || c == nil || c.remote == nil || actor.IsZero() || err != nil || id == uuid.Nil || id.String() != grantID {
		return host.ErrReadSessionDenied
	}
	var entry *catalogEntry
	for _, candidate := range c.entries {
		if candidate.operation.ID == operationID {
			entry = candidate
			break
		}
	}
	if entry == nil || entry.operation.Policy != PolicyDelegated {
		return host.ErrReadSessionDenied
	}
	operation, err := remoteOperationFor(entry)
	if err != nil {
		return err
	}
	h := c.remote
	return h.grants.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var clientID string
		err := tx.QueryRow(ctx, `SELECT client_id FROM admin_mcp_remote_grants
			WHERE id=$1 AND issuer=$2 AND resource=$3 AND actor_admin_id=$4 AND actor_subject_id=$5`,
			id, h.issuer, h.resource, actor.AdminID, actor.SubjectID).Scan(&clientID)
		if errors.Is(err, pgx.ErrNoRows) {
			return host.ErrReadSessionDenied
		}
		if err != nil {
			return err
		}
		grant := remoteGrant{ID: id, Binding: h.binding(clientID), Actor: actor}
		return h.remoteAdmission(grant, entry, operation, remoteBearerProof{})(ctx)
	})
}
