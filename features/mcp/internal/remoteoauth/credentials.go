package remoteoauth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ory/fosite"
)

type credentialKind string

const (
	codeCredential    credentialKind = "code"
	pkceCredential    credentialKind = "pkce"
	accessCredential  credentialKind = "access"
	refreshCredential credentialKind = "refresh"
)

type requestSnapshot struct {
	Version           int                            `json:"version"`
	RequestedAt       time.Time                      `json:"requestedAt"`
	Subject           string                         `json:"subject"`
	ExpiresAt         map[fosite.TokenType]time.Time `json:"expiresAt"`
	RequestedScopes   fosite.Arguments               `json:"requestedScopes"`
	GrantedScopes     fosite.Arguments               `json:"grantedScopes"`
	RequestedAudience fosite.Arguments               `json:"requestedAudience"`
	GrantedAudience   fosite.Arguments               `json:"grantedAudience"`
	Form              url.Values                     `json:"form"`
}

func snapshotRequest(kind credentialKind, request fosite.Requester) (requestSnapshot, time.Time, error) {
	session := request.GetSession()
	if session == nil || session.GetSubject() == "" || request.GetClient() == nil || !validRequestID(request.GetID()) {
		return requestSnapshot{}, time.Time{}, errors.New("invalid remote OAuth request state")
	}
	var tokenType fosite.TokenType
	var formFields []string
	switch kind {
	case codeCredential:
		tokenType, formFields = fosite.AuthorizeCode, []string{"redirect_uri"}
	case pkceCredential:
		tokenType, formFields = fosite.AuthorizeCode, []string{"code_challenge", "code_challenge_method"}
	case accessCredential:
		tokenType = fosite.AccessToken
	case refreshCredential:
		tokenType = fosite.RefreshToken
	}
	expiresAt := session.GetExpiresAt(tokenType)
	if expiresAt.IsZero() {
		return requestSnapshot{}, time.Time{}, errors.New("remote OAuth credential has no expiration")
	}
	form := make(url.Values, len(formFields))
	for _, key := range formFields {
		if val := request.GetRequestForm().Get(key); val != "" {
			form.Set(key, val)
		}
	}
	return requestSnapshot{
		Version: 1, RequestedAt: request.GetRequestedAt(), Subject: session.GetSubject(),
		ExpiresAt:       map[fosite.TokenType]time.Time{tokenType: expiresAt},
		RequestedScopes: request.GetRequestedScopes(), GrantedScopes: request.GetGrantedScopes(),
		RequestedAudience: request.GetRequestedAudience(), GrantedAudience: request.GetGrantedAudience(), Form: form,
	}, expiresAt, nil
}

func validRequestID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed != uuid.Nil && parsed.String() == id
}

func (s *Store) create(ctx context.Context, kind credentialKind, signature string, request fosite.Requester) error {
	tx, err := s.transaction(ctx)
	if err != nil {
		return err
	}
	if signature == "" || request == nil || !request.GetGrantedAudience().ExactOne(s.resource) {
		return errors.New("invalid remote OAuth credential")
	}
	snapshot, expiresAt, err := snapshotRequest(kind, request)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(signature))
	requestID := request.GetID()
	if err := s.lockFamily(ctx, tx, requestID); err != nil {
		return err
	}
	if kind == codeCredential {
		if err := s.markClientClaimed(ctx, tx, request.GetClient().GetID()); err != nil {
			return err
		}
	} else if _, err := s.GetClient(ctx, request.GetClient().GetID()); err != nil {
		return err
	}
	if kind == codeCredential || kind == refreshCredential {
		if err := s.pruneExpired(ctx, tx); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_mcp_oauth_credentials
		(issuer, resource, kind, signature_hash, request_id, client_id, expires_at, request_snapshot)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, s.issuer, s.resource, kind, digest[:], requestID,
		request.GetClient().GetID(), expiresAt, payload)
	return err
}

func (s *Store) pruneExpired(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `WITH expired AS (
		SELECT kind, signature_hash FROM admin_mcp_oauth_credentials
		WHERE issuer=$1 AND resource=$2 AND expires_at <= clock_timestamp()
		ORDER BY expires_at LIMIT 64 FOR UPDATE SKIP LOCKED
	) DELETE FROM admin_mcp_oauth_credentials c USING expired
	WHERE c.issuer=$1 AND c.resource=$2 AND c.kind=expired.kind AND c.signature_hash=expired.signature_hash`, s.issuer, s.resource)
	return err
}

func (s *Store) load(ctx context.Context, tx pgx.Tx, kind credentialKind, signature string) (*fosite.Request, bool, error) {
	var requestID, clientID string
	var inactive bool
	var payload []byte
	digest := sha256.Sum256([]byte(signature))
	err := tx.QueryRow(ctx, `SELECT request_id::text, client_id, inactive, request_snapshot
		FROM admin_mcp_oauth_credentials WHERE issuer=$1 AND resource=$2 AND kind=$3 AND signature_hash=$4
		AND expires_at > clock_timestamp()`, s.issuer, s.resource, kind, digest[:]).Scan(&requestID, &clientID, &inactive, &payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, fosite.ErrNotFound
	}
	if err != nil {
		return nil, false, err
	}
	var snapshot requestSnapshot
	if err := json.Unmarshal(payload, &snapshot); err != nil {
		return nil, false, errors.New("invalid persisted remote OAuth request state")
	}
	if snapshot.Version != 1 || !snapshot.GrantedAudience.ExactOne(s.resource) || snapshot.Subject == "" {
		return nil, false, fosite.ErrNotFound
	}
	client, err := s.GetClient(ctx, clientID)
	if err != nil {
		return nil, false, err
	}
	request := &fosite.Request{
		ID: requestID, Client: client, RequestedAt: snapshot.RequestedAt, Form: snapshot.Form,
		RequestedScope: snapshot.RequestedScopes, GrantedScope: snapshot.GrantedScopes,
		RequestedAudience: snapshot.RequestedAudience, GrantedAudience: snapshot.GrantedAudience,
		Session: &fosite.DefaultSession{Subject: snapshot.Subject, ExpiresAt: snapshot.ExpiresAt},
	}
	return request, inactive, nil
}

func (s *Store) get(ctx context.Context, kind credentialKind, signature string) (fosite.Requester, error) {
	tx, err := s.transaction(ctx)
	if err != nil {
		return nil, err
	}
	if signature == "" {
		return nil, fosite.ErrNotFound
	}
	attempt, bound := ctx.Value(credentialContextKey{}).(credentialAttempt)
	if !bound && kind != accessCredential {
		return nil, fosite.ErrNotFound
	}
	request, inactive, err := s.load(ctx, tx, kind, signature)
	if err != nil {
		return nil, err
	}
	if bound {
		if !attempt.matches(ctx, kind, request) {
			return nil, fosite.ErrNotFound
		}
		// The first lookup identifies the family. Re-read its state under the lock:
		// another replica may have consumed or revoked this credential meanwhile.
		if err := s.lockFamily(ctx, tx, request.ID); err != nil {
			return nil, err
		}
		request, inactive, err = s.load(ctx, tx, kind, signature)
		if err != nil {
			return nil, err
		}
	}
	if !inactive {
		return request, nil
	}
	switch kind {
	case codeCredential:
		tx.security.replayedID = request.ID
		return request, fosite.ErrInvalidatedAuthorizeCode
	case refreshCredential:
		tx.security.replayedID = request.ID
		return request, fosite.ErrInactiveToken
	default:
		return nil, fosite.ErrNotFound
	}
}

func (attempt credentialAttempt) matches(ctx context.Context, kind credentialKind, request *fosite.Request) bool {
	if attempt.value == "" || attempt.strategy == nil || attempt.clientID == "" || attempt.clientID != request.GetClient().GetID() {
		return false
	}
	switch kind {
	case codeCredential, pkceCredential:
		return attempt.strategy.ValidateAuthorizeCode(ctx, request, attempt.value) == nil
	case accessCredential:
		return attempt.strategy.ValidateAccessToken(ctx, request, attempt.value) == nil
	case refreshCredential:
		return attempt.strategy.ValidateRefreshToken(ctx, request, attempt.value) == nil
	default:
		return false
	}
}

func (s *Store) CreateAuthorizeCodeSession(ctx context.Context, signature string, request fosite.Requester) error {
	return s.create(ctx, codeCredential, signature, request)
}

func (s *Store) GetAuthorizeCodeSession(ctx context.Context, signature string, _ fosite.Session) (fosite.Requester, error) {
	return s.get(ctx, codeCredential, signature)
}

func (s *Store) InvalidateAuthorizeCodeSession(ctx context.Context, signature string) error {
	return s.consume(ctx, codeCredential, signature, "")
}

func (s *Store) CreateAccessTokenSession(ctx context.Context, signature string, request fosite.Requester) error {
	return s.create(ctx, accessCredential, signature, request)
}

func (s *Store) GetAccessTokenSession(ctx context.Context, signature string, _ fosite.Session) (fosite.Requester, error) {
	return s.get(ctx, accessCredential, signature)
}

func (s *Store) DeleteAccessTokenSession(ctx context.Context, signature string) error {
	return s.deleteSignature(ctx, accessCredential, signature)
}

func (s *Store) CreateRefreshTokenSession(ctx context.Context, signature, _ string, request fosite.Requester) error {
	return s.create(ctx, refreshCredential, signature, request)
}

func (s *Store) GetRefreshTokenSession(ctx context.Context, signature string, _ fosite.Session) (fosite.Requester, error) {
	return s.get(ctx, refreshCredential, signature)
}

func (s *Store) DeleteRefreshTokenSession(ctx context.Context, signature string) error {
	return s.deleteSignature(ctx, refreshCredential, signature)
}

func (s *Store) CreatePKCERequestSession(ctx context.Context, signature string, request fosite.Requester) error {
	return s.create(ctx, pkceCredential, signature, request)
}

func (s *Store) GetPKCERequestSession(ctx context.Context, signature string, _ fosite.Session) (fosite.Requester, error) {
	return s.get(ctx, pkceCredential, signature)
}

func (s *Store) DeletePKCERequestSession(ctx context.Context, signature string) error {
	return s.deleteSignature(ctx, pkceCredential, signature)
}

func (s *Store) deleteSignature(ctx context.Context, kind credentialKind, signature string) error {
	tx, err := s.transaction(ctx)
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(signature))
	_, err = tx.Exec(ctx, `DELETE FROM admin_mcp_oauth_credentials
		WHERE issuer=$1 AND resource=$2 AND kind=$3 AND signature_hash=$4`, s.issuer, s.resource, kind, digest[:])
	return err
}

func (s *Store) consume(ctx context.Context, kind credentialKind, signature, requestID string) error {
	tx, err := s.transaction(ctx)
	if err != nil {
		return err
	}
	if requestID == "" {
		request, _, err := s.load(ctx, tx, kind, signature)
		if err != nil {
			return err
		}
		requestID = request.ID
	}
	if err := s.lockFamily(ctx, tx, requestID); err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(signature))
	result, err := tx.Exec(ctx, `UPDATE admin_mcp_oauth_credentials SET inactive=TRUE
		WHERE issuer=$1 AND resource=$2 AND kind=$3 AND signature_hash=$4 AND request_id=$5
		AND inactive=FALSE AND expires_at > clock_timestamp()`, s.issuer, s.resource, kind, digest[:], requestID)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return fosite.ErrNotFound
	}
	return nil
}
