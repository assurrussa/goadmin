package mcp

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/assurrussa/goadmin/host"
)

func (h *remoteHandler) diagnoseConnection(ctx context.Context, actor host.Actor, id string,
	entry *catalogEntry,
) (catalogDiagnosticResult, error) {
	denied := catalogDiagnosticResult{Connection: diagnosticNotChecked, Availability: diagnosticDenied}
	result := catalogDiagnosticResult{
		Connection: diagnosticMissing, Availability: diagnosticNotChecked, Policy: entry.operation.Policy,
	}
	err := h.grants.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockRemoteGrantActor(ctx, tx, actor); err != nil {
			return err
		}
		if err := h.checkRemoteOperation(ctx, tx, actor, entry); err != nil {
			return err
		}
		if id == "" {
			var exists bool
			err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM admin_mcp_remote_grants
                WHERE issuer=$1 AND resource=$2 AND actor_admin_id=$3 AND actor_subject_id=$4
                AND revoked_at IS NULL AND expires_at > clock_timestamp())`,
				h.issuer, h.resource, actor.AdminID, actor.SubjectID).Scan(&exists)
			if exists {
				result.Connection, result.Availability = diagnosticActive, diagnosticChoose
			}
			return err
		}
		connection, granted, err := h.diagnosticRemoteGrant(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		result.Connection = connection
		if connection != diagnosticActive {
			return nil
		}
		operation, err := remoteOperationFor(entry)
		if err != nil {
			return err
		}
		result.Availability = diagnosticRemoteAvailability(granted, operation)
		return nil
	})
	if errors.Is(err, errRemoteGrantUnavailable) {
		return denied, nil
	}
	return result, err
}

func (h *remoteHandler) diagnosticRemoteGrant(ctx context.Context, tx pgx.Tx, actor host.Actor, id string,
) (string, []remoteGrantOperation, error) {
	ref, _ := uuid.Parse(id)
	if ref == uuid.Nil || ref.String() != id {
		return diagnosticMissing, nil, nil
	}
	var granted []remoteGrantOperation
	var revoked, expired bool
	err := tx.QueryRow(ctx, `SELECT revoked_at IS NOT NULL, expires_at <= clock_timestamp(), operations
		FROM admin_mcp_remote_grants
		WHERE id=$1 AND issuer=$2 AND resource=$3 AND actor_admin_id=$4 AND actor_subject_id=$5`,
		ref, h.issuer, h.resource, actor.AdminID, actor.SubjectID).Scan(&revoked, &expired, &granted)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return diagnosticMissing, nil, nil
	case err != nil:
		return "", nil, err
	case revoked:
		return diagnosticRevoked, nil, nil
	case expired:
		return diagnosticExpired, nil, nil
	default:
		return diagnosticActive, granted, nil
	}
}

func diagnosticRemoteAvailability(granted []remoteGrantOperation, operation remoteGrantOperation) string {
	i := slices.IndexFunc(granted, func(item remoteGrantOperation) bool { return item.ID == operation.ID })
	switch {
	case i < 0:
		return diagnosticNotGranted
	case granted[i] != operation:
		return diagnosticStale
	default:
		return diagnosticAvailable
	}
}
