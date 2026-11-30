package mcp

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/assurrussa/goauth"
	pgstore "github.com/assurrussa/outbox/backends/pgsql/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/assurrussa/goadmin/host"
)

const (
	remoteGrantMaxLifetime   = 8 * time.Hour
	remoteGrantMaxOperations = 64
)

var (
	errRemoteGrantInvalid     = errors.New("mcp: invalid remote grant")
	errRemoteGrantUnavailable = errors.New("mcp: remote grant unavailable")
)

type remoteGrantBinding struct {
	Issuer, Resource, ClientID string
}

// A grant pins the operation's identity, execution policy and fingerprint.
// The catalog supplies the fingerprint for the current allowlisted operation.
type remoteGrantOperation struct {
	ID          string            `json:"id"`
	Version     string            `json:"version"`
	Policy      OperationPolicy   `json:"policy"`
	Fingerprint [sha256.Size]byte `json:"fingerprint"`
}

type remoteGrant struct {
	ID         uuid.UUID
	Binding    remoteGrantBinding
	Actor      host.Actor
	Operations []remoteGrantOperation
	CreatedAt  time.Time
	ExpiresAt  time.Time
}

type remoteGrantStore struct {
	tx host.StoragePgsqlTxManager
}

func (s remoteGrantStore) approve(ctx context.Context, binding remoteGrantBinding, actor host.Actor,
	operations []remoteGrantOperation, lifetime time.Duration,
) (remoteGrant, error) {
	if !validRemoteGrantBinding(binding) || !validRemoteGrantOperations(operations) ||
		lifetime < time.Microsecond || lifetime > remoteGrantMaxLifetime {
		return remoteGrant{}, errRemoteGrantInvalid
	}
	grant := remoteGrant{Binding: binding, Actor: actor, Operations: slices.Clone(operations)}
	var err error
	grant.ID, err = uuid.NewRandom()
	if err != nil {
		return remoteGrant{}, fmt.Errorf("mcp: create remote grant ID: %w", err)
	}
	err = s.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockRemoteGrantActor(ctx, tx, actor); err != nil {
			return err
		}
		now, err := actionClock(ctx, tx)
		if err != nil {
			return err
		}
		grant.CreatedAt, grant.ExpiresAt = now, now.Add(lifetime).Truncate(time.Microsecond)
		_, err = tx.Exec(ctx, `INSERT INTO admin_mcp_remote_grants
			(id, issuer, resource, client_id, actor_admin_id, actor_subject_id, operations, created_at, expires_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, grant.ID, binding.Issuer, binding.Resource, binding.ClientID,
			actor.AdminID, actor.SubjectID, grant.Operations, grant.CreatedAt, grant.ExpiresAt)
		return err
	})
	if err != nil {
		return remoteGrant{}, err
	}
	return grant, nil
}

// lookup also serves OAuth token issuance/refresh. If the caller has already
// opened a transaction, the grant and identity locks remain held until commit.
func (s remoteGrantStore) lookup(ctx context.Context, id uuid.UUID, binding remoteGrantBinding) (remoteGrant, error) {
	if id == uuid.Nil || !validRemoteGrantBinding(binding) {
		return remoteGrant{}, errRemoteGrantUnavailable
	}
	var grant remoteGrant
	err := s.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		grant, err = loadActiveRemoteGrant(ctx, tx, id, binding)
		return err
	})
	if err != nil {
		return remoteGrant{}, err
	}
	return grant, nil
}

// admit runs on the actual mutation transaction after mutation lock waits. A
// concurrent revocation cannot complete until already-admitted work finishes.
func (s remoteGrantStore) admit(ctx context.Context, id uuid.UUID, binding remoteGrantBinding, actor host.Actor,
	operation remoteGrantOperation,
) error {
	if ctx == nil || pgstore.GetTx(ctx) == nil || !validRemoteGrantOperation(operation) {
		return errRemoteGrantUnavailable
	}
	grant, err := s.lookup(ctx, id, binding)
	if err != nil {
		return err
	}
	if grant.Actor != actor || !slices.Contains(grant.Operations, operation) {
		return errRemoteGrantUnavailable
	}
	return nil
}

func (s remoteGrantStore) revoke(ctx context.Context, id uuid.UUID, actor host.Actor) (bool, error) {
	if id == uuid.Nil || !validRemoteGrantActor(actor) {
		return false, nil
	}
	var revoked bool
	err := s.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		// The lookup and revoke paths lock the grant before the actor rows.
		var rowID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM admin_mcp_remote_grants
			WHERE id=$1 AND actor_admin_id=$2 AND actor_subject_id=$3 AND revoked_at IS NULL FOR UPDATE`,
			id, actor.AdminID, actor.SubjectID).Scan(&rowID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := lockRemoteGrantActor(ctx, tx, actor); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE admin_mcp_remote_grants SET revoked_at=clock_timestamp() WHERE id=$1`, id)
		revoked = tag.RowsAffected() == 1
		return err
	})
	return revoked && err == nil, err
}

// revokeBound is for the issuer after verifying a credential to the exact
// binding. It can retire a grant even when its former owner is no longer active.
func (s remoteGrantStore) revokeBound(ctx context.Context, id uuid.UUID, binding remoteGrantBinding) error {
	if id == uuid.Nil || !validRemoteGrantBinding(binding) {
		return errRemoteGrantUnavailable
	}
	return s.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE admin_mcp_remote_grants SET revoked_at=clock_timestamp()
			WHERE id=$1 AND issuer=$2 AND resource=$3 AND client_id=$4 AND revoked_at IS NULL`,
			id, binding.Issuer, binding.Resource, binding.ClientID)
		return err
	})
}

func (s remoteGrantStore) startConsent(ctx context.Context, actor host.Actor, sessionID string,
	digest [sha256.Size]byte,
) (uuid.UUID, error) {
	if !validActionText(sessionID, 256) || digest == [sha256.Size]byte{} {
		return uuid.Nil, errRemoteGrantInvalid
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return uuid.Nil, fmt.Errorf("mcp: create remote consent ID: %w", err)
	}
	session := sha256.Sum256([]byte(sessionID))
	err = s.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockRemoteGrantActor(ctx, tx, actor); err != nil {
			return err
		}
		// Prune a bounded batch of abandoned intents without waiting for a
		// concurrent approval holding an intent lock.
		_, err := tx.Exec(ctx, `DELETE FROM admin_mcp_remote_consent WHERE id IN (
			SELECT id FROM admin_mcp_remote_consent WHERE expires_at <= clock_timestamp()
			ORDER BY expires_at LIMIT 64 FOR UPDATE SKIP LOCKED
		)`)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO admin_mcp_remote_consent
			(id, actor_admin_id, actor_subject_id, session_digest, request_digest)
			VALUES ($1,$2,$3,$4,$5)`, id, actor.AdminID, actor.SubjectID, session[:], digest[:])
		return err
	})
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// consumeConsent requires the ambient transaction that will create the grant
// and authorization code. A downstream failure restores the pending intent.
func (s remoteGrantStore) consumeConsent(ctx context.Context, id uuid.UUID, actor host.Actor, sessionID string,
	digest [sha256.Size]byte,
) error {
	if ctx == nil || pgstore.GetTx(ctx) == nil || id == uuid.Nil || !validRemoteGrantActor(actor) ||
		!validActionText(sessionID, 256) || digest == [sha256.Size]byte{} {
		return errRemoteGrantUnavailable
	}
	session := sha256.Sum256([]byte(sessionID))
	return s.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var expires time.Time
		err := tx.QueryRow(ctx, `SELECT expires_at FROM admin_mcp_remote_consent WHERE id=$1 AND actor_admin_id=$2
			AND actor_subject_id=$3 AND session_digest=$4 AND request_digest=$5 FOR UPDATE`,
			id, actor.AdminID, actor.SubjectID, session[:], digest[:]).Scan(&expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return errRemoteGrantUnavailable
		}
		if err != nil {
			return err
		}
		if err := lockRemoteGrantActor(ctx, tx, actor); err != nil {
			return err
		}
		now, err := actionClock(ctx, tx)
		if err != nil {
			return err
		}
		if !now.Before(expires) {
			return errRemoteGrantUnavailable
		}
		_, err = tx.Exec(ctx, `DELETE FROM admin_mcp_remote_consent WHERE id=$1`, id)
		return err
	})
}

func loadActiveRemoteGrant(ctx context.Context, tx pgx.Tx, id uuid.UUID, binding remoteGrantBinding) (remoteGrant, error) {
	grant := remoteGrant{ID: id, Binding: binding}
	var revoked pgtype.Timestamptz
	err := tx.QueryRow(ctx, `SELECT actor_admin_id,actor_subject_id::text,operations,created_at,expires_at,revoked_at
		FROM admin_mcp_remote_grants WHERE id=$1 AND issuer=$2 AND resource=$3 AND client_id=$4 FOR SHARE`,
		id, binding.Issuer, binding.Resource, binding.ClientID).Scan(
		&grant.Actor.AdminID, &grant.Actor.SubjectID, &grant.Operations, &grant.CreatedAt, &grant.ExpiresAt, &revoked,
	)
	if errors.Is(err, pgx.ErrNoRows) || revoked.Valid {
		return remoteGrant{}, errRemoteGrantUnavailable
	}
	if err != nil {
		return remoteGrant{}, err
	}
	if !validRemoteGrantOperations(grant.Operations) {
		return remoteGrant{}, errRemoteGrantUnavailable
	}
	if err := lockRemoteGrantActor(ctx, tx, grant.Actor); err != nil {
		return remoteGrant{}, err
	}
	// Evaluate expiry in a separate statement after both row-lock waits.
	now, err := actionClock(ctx, tx)
	if err != nil {
		return remoteGrant{}, err
	}
	if !now.Before(grant.ExpiresAt) {
		return remoteGrant{}, errRemoteGrantUnavailable
	}
	return grant, nil
}

func lockRemoteGrantActor(ctx context.Context, tx pgx.Tx, actor host.Actor) error {
	if !validRemoteGrantActor(actor) {
		return errRemoteGrantUnavailable
	}
	var id int64
	// The active-identity and membership predicates match host.RequireActiveAdmin.
	err := tx.QueryRow(ctx, `SELECT a.id FROM auth_subjects s JOIN administrations a ON a.subject_id=s.id
		WHERE a.id=$1 AND s.id=$2 AND s.status='active' AND s.retired_at IS NULL AND a.deleted_at IS NULL
		FOR SHARE OF s,a`, actor.AdminID, actor.SubjectID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errRemoteGrantUnavailable
	}
	return err
}

func validRemoteGrantActor(actor host.Actor) bool {
	subject, err := goauth.ParseSubjectID(actor.SubjectID)
	return actor.AdminID > 0 && err == nil && !subject.IsZero() && subject.String() == actor.SubjectID
}

func validRemoteGrantBinding(binding remoteGrantBinding) bool {
	return validRemoteGrantURL(binding.Issuer) && validRemoteGrantURL(binding.Resource) &&
		validActionText(binding.ClientID, 256)
}

func validRemoteGrantURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && len(value) <= 2048 && u.Scheme == schemeHTTPS && u.Hostname() != "" &&
		u.User == nil && u.Opaque == "" && u.Fragment == "" && u.RawQuery == "" && !u.ForceQuery && u.String() == value
}

func validRemoteGrantOperations(operations []remoteGrantOperation) bool {
	if len(operations) == 0 || len(operations) > remoteGrantMaxOperations {
		return false
	}
	seen := make(map[string]struct{}, len(operations))
	for _, operation := range operations {
		if _, exists := seen[operation.ID]; exists || !validRemoteGrantOperation(operation) {
			return false
		}
		seen[operation.ID] = struct{}{}
	}
	return true
}

func validRemoteGrantOperation(operation remoteGrantOperation) bool {
	return validActionText(operation.ID, 256) && validActionText(operation.Version, 128) &&
		(operation.Policy == PolicyRead || operation.Policy == PolicyConfirmed || operation.Policy == PolicyDelegated) &&
		operation.Fingerprint != [sha256.Size]byte{}
}

func (s remoteGrantStore) run(ctx context.Context, fn func(context.Context, pgx.Tx) error) error {
	if s.tx == nil || ctx == nil {
		return errors.New("mcp: remote grant transaction manager unavailable")
	}
	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		tx := pgstore.GetTx(ctx)
		if tx == nil {
			return errors.New("mcp: transaction manager did not provide a PostgreSQL transaction")
		}
		return fn(ctx, tx)
	})
}
