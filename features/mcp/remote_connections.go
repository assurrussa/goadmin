package mcp

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/assurrussa/goadmin/host"
)

func (h *remoteHandler) catalogConnections(ctx context.Context, actor host.Actor) ([]catalogConnection, error) {
	connections := []catalogConnection{}
	err := h.grants.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockRemoteGrantActor(ctx, tx, actor); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id::text, expires_at FROM admin_mcp_remote_grants
			WHERE issuer=$1 AND resource=$2 AND actor_admin_id=$3 AND actor_subject_id=$4
			AND revoked_at IS NULL AND expires_at > clock_timestamp() ORDER BY expires_at, id`,
			h.issuer, h.resource, actor.AdminID, actor.SubjectID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			connection := catalogConnection{Kind: "oauth"}
			if err := rows.Scan(&connection.ID, &connection.ExpiresAt); err != nil {
				return err
			}
			connections = append(connections, connection)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return connections, nil
}

func (h *remoteHandler) revokeCatalogConnection(ctx context.Context, actor host.Actor, rawID string) error {
	id, err := uuid.Parse(rawID)
	if err != nil || id == uuid.Nil || id.String() != rawID || !validRemoteGrantActor(actor) {
		return errRemoteGrantUnavailable
	}
	return h.store.RunInTx(ctx, func(ctx context.Context) error {
		if err := h.checkRemoteConnectionOwner(ctx, actor, id); err != nil {
			return err
		}
		// Token exchange and RFC 7009 revocation acquire the OAuth family
		// lock first. Keep the same family → grant lock order here.
		if err := h.store.RevokeCredentials(ctx, id.String()); err != nil {
			return err
		}
		revoked, err := h.grants.revoke(ctx, id, actor)
		if err != nil {
			return err
		}
		if !revoked {
			return errRemoteGrantUnavailable
		}
		return nil
	})
}

func (h *remoteHandler) checkRemoteConnectionOwner(ctx context.Context, actor host.Actor, id uuid.UUID) error {
	// Only the credential-family transaction below can take the grant lock.
	// Actor, issuer and resource are immutable for an existing grant.
	return h.grants.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var found bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM admin_mcp_remote_grants
			WHERE id=$1 AND issuer=$2 AND resource=$3 AND actor_admin_id=$4 AND actor_subject_id=$5
			AND revoked_at IS NULL)`, id, h.issuer, h.resource, actor.AdminID, actor.SubjectID).Scan(&found)
		if err == nil && !found {
			return errRemoteGrantUnavailable
		}
		return err
	})
}
