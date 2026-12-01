package remoteoauth

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// RotateRefreshToken consumes the particular presented refresh credential and
// invalidates its old access credentials. Fosite installs the next pair in the
// same outer transaction, so this does not revoke the durable grant.
func (s *Store) RotateRefreshToken(ctx context.Context, requestID, refreshSignature string) error {
	if !validRequestID(requestID) {
		return errors.New("invalid remote OAuth grant identifier")
	}
	if err := s.consume(ctx, refreshCredential, refreshSignature, requestID); err != nil {
		return err
	}
	tx, err := s.transaction(ctx)
	if err != nil {
		return err
	}
	return s.invalidateKind(ctx, tx, requestID, accessCredential)
}

func (s *Store) RevokeAccessToken(ctx context.Context, requestID string) error {
	return s.revokeKind(ctx, requestID, accessCredential)
}

func (s *Store) RevokeRefreshToken(ctx context.Context, requestID string) error {
	return s.revokeKind(ctx, requestID, refreshCredential)
}

func (s *Store) revokeKind(ctx context.Context, requestID string, kind credentialKind) error {
	tx, err := s.transaction(ctx)
	if err != nil {
		return err
	}
	if !validRequestID(requestID) {
		return errors.New("invalid remote OAuth grant identifier")
	}
	if err := s.lockFamily(ctx, tx, requestID); err != nil {
		return err
	}
	if err := s.invalidateKind(ctx, tx, requestID, kind); err != nil {
		return err
	}
	if tx.security.revokedID != requestID {
		tx.security.revokedID = requestID
		tx.security.accessRevoked = false
		tx.security.refreshRevoked = false
	}
	tx.security.accessRevoked = tx.security.accessRevoked || kind == accessCredential
	tx.security.refreshRevoked = tx.security.refreshRevoked || kind == refreshCredential
	return nil
}

func (s *Store) invalidateKind(ctx context.Context, tx pgx.Tx, requestID string, kind credentialKind) error {
	_, err := tx.Exec(ctx, `UPDATE admin_mcp_oauth_credentials SET inactive=TRUE
		WHERE issuer=$1 AND resource=$2 AND request_id=$3 AND kind=$4 AND inactive=FALSE`,
		s.issuer, s.resource, requestID, kind)
	return err
}

// RevokeCredentials invalidates every OAuth artifact for the durable grant. The
// caller must authorize the grant revocation and persist it in the same outer
// transaction. Acquire this store's family lock before locking the grant row.
func (s *Store) RevokeCredentials(ctx context.Context, requestID string) error {
	tx, err := s.transaction(ctx)
	if err != nil {
		return err
	}
	if !validRequestID(requestID) {
		return errors.New("invalid remote OAuth grant identifier")
	}
	if err := s.lockFamily(ctx, tx, requestID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE admin_mcp_oauth_credentials SET inactive=TRUE
		WHERE issuer=$1 AND resource=$2 AND request_id=$3 AND inactive=FALSE`, s.issuer, s.resource, requestID)
	return err
}
