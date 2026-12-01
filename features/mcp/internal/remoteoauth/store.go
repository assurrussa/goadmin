// Package remoteoauth persists the opt-in MCP issuer's Fosite state in PostgreSQL.
package remoteoauth

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	pgstorage "github.com/assurrussa/outbox/backends/pgsql/storage"
	"github.com/jackc/pgx/v5"
	"github.com/ory/fosite"
	"github.com/ory/fosite/handler/oauth2"
	"github.com/ory/fosite/handler/pkce"
	"github.com/ory/fosite/storage"

	"github.com/assurrussa/goadmin/host"
)

// Store persists clients and opaque-code, PKCE and token state for one issuer/resource.
// It borrows the host's transaction manager.
type Store struct {
	tx               host.StoragePgsqlTxManager
	issuer, resource string
	staticClients    map[string]*fosite.DefaultClient
}

var (
	_ fosite.ClientManager          = (*Store)(nil)
	_ oauth2.CoreStorage            = (*Store)(nil)
	_ oauth2.TokenRevocationStorage = (*Store)(nil)
	_ pkce.PKCERequestStorage       = (*Store)(nil)
	_ storage.Transactional         = (*Store)(nil)
)

const (
	registrationCapacity = 128
	registrationGrace    = 24 * time.Hour
)

// ErrRegistrationCapacity indicates that an issuer's dynamic registration store is full.
var ErrRegistrationCapacity = errors.New("remote OAuth client registration capacity reached")

func NewStore(tx host.StoragePgsqlTxManager, issuer, resource string, staticClients ...*fosite.DefaultClient) (*Store, error) {
	if tx == nil || issuer == "" || resource == "" {
		return nil, errors.New("remote OAuth requires a transaction manager, issuer and resource")
	}
	s := &Store{
		tx: tx, issuer: issuer, resource: resource,
		staticClients: make(map[string]*fosite.DefaultClient, len(staticClients)),
	}
	for _, client := range staticClients {
		if err := s.validateClient(client); err != nil {
			return nil, err
		}
		if s.staticClients[client.ID] != nil {
			return nil, errors.New("duplicate configured remote OAuth public client")
		}
		s.staticClients[client.ID] = copyClient(client)
	}
	return s, nil
}

type (
	storeContextKey      struct{}
	credentialContextKey struct{}
)

type requestTransaction struct {
	owner *Store
	pgx.Tx
	fositeSavepoint bool
	security        *securityOutcome
}

type securityOutcome struct {
	replayedID     string
	revokedID      string
	accessRevoked  bool
	refreshRevoked bool
}

type credentialAttempt struct {
	clientID string
	value    string
	strategy oauth2.CoreStrategy
}

// WithCredential supplies the public client and unmodified credential for a token
// or revocation request. Storage verifies them before classifying any replay.
func WithCredential(ctx context.Context, clientID, presentedToken string, strategy oauth2.CoreStrategy) context.Context {
	return context.WithValue(ctx, credentialContextKey{}, credentialAttempt{clientID, presentedToken, strategy})
}

// ReplayRevoked reports a checked replay whose two Fosite credential invalidations
// succeeded. The caller should revoke the associated product grant in the same
// transaction and commit that change before returning the invalid-grant response.
func ReplayRevoked(ctx context.Context) (string, bool) {
	id, revoked := RevokedRequest(ctx)
	req, _ := ctx.Value(storeContextKey{}).(*requestTransaction)
	if !revoked || req.security.replayedID != id {
		return "", false
	}
	return id, true
}

// RevokedRequest identifies the credential family invalidated by Fosite, if any.
// An unknown or already unusable token has no grant to revoke and RFC 7009
// deliberately returns a successful response in that case.
func RevokedRequest(ctx context.Context) (string, bool) {
	req, _ := ctx.Value(storeContextKey{}).(*requestTransaction)
	if req == nil || req.security.revokedID == "" || !req.security.accessRevoked || !req.security.refreshRevoked {
		return "", false
	}
	return req.security.revokedID, true
}

// RunInTx is the outer unit of work for a full OAuth request. In particular it
// must enclose both request validation and issuance on the token endpoint.
func (s *Store) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	if req, _ := ctx.Value(storeContextKey{}).(*requestTransaction); req != nil && req.owner == s {
		return fn(ctx)
	}
	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		tx := pgstorage.GetTx(ctx)
		if tx == nil {
			return errors.New("remote OAuth transaction manager did not provide a PostgreSQL transaction")
		}
		req := &requestTransaction{owner: s, Tx: tx, security: &securityOutcome{}}
		return fn(context.WithValue(ctx, storeContextKey{}, req))
	})
}

func (s *Store) transaction(ctx context.Context) (*requestTransaction, error) {
	req, _ := ctx.Value(storeContextKey{}).(*requestTransaction)
	if req == nil || req.owner != s {
		return nil, errors.New("remote OAuth requires an outer request transaction")
	}
	return req, nil
}

func (s *Store) BeginTX(ctx context.Context) (context.Context, error) {
	outer, err := s.transaction(ctx)
	if err != nil {
		return ctx, err
	}
	tx, err := outer.Begin(ctx)
	if err != nil {
		return ctx, err
	}
	nested := &requestTransaction{owner: s, Tx: tx, fositeSavepoint: true, security: outer.security}
	return context.WithValue(ctx, storeContextKey{}, nested), nil
}

func (s *Store) Commit(ctx context.Context) error {
	tx, err := s.fositeTransaction(ctx)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) Rollback(ctx context.Context) error {
	tx, err := s.fositeTransaction(ctx)
	if err != nil {
		return err
	}
	err = tx.Rollback(ctx)
	if errors.Is(err, pgx.ErrTxClosed) {
		return nil
	}
	return err
}

func (s *Store) fositeTransaction(ctx context.Context) (pgx.Tx, error) {
	tx, err := s.transaction(ctx)
	if err != nil {
		return nil, err
	}
	if !tx.fositeSavepoint {
		return nil, errors.New("remote OAuth cannot complete the outer transaction through Fosite")
	}
	return tx.Tx, nil
}

// RegisterClient reuses or persists a public DCR client for one exact redirect,
// after host policy has validated it. An unclaimed client has 24 hours from
// its last registration before it can be collected.
func (s *Store) RegisterClient(ctx context.Context, client *fosite.DefaultClient) (*fosite.DefaultClient, error) {
	if err := s.validateClient(client); err != nil {
		return nil, err
	}
	if len(client.RedirectURIs) != 1 || client.RedirectURIs[0] == "" {
		return nil, errors.New("remote OAuth dynamic registration requires one exact redirect URI")
	}
	if s.staticClients[client.ID] != nil {
		return nil, errors.New("remote OAuth client ID is reserved by host configuration")
	}
	tx, err := s.transaction(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.lockFamily(ctx, tx, "client-registration"); err != nil {
		return nil, err
	}
	existing := &fosite.DefaultClient{Public: true, ResponseTypes: []string{"code"}, Audience: []string{s.resource}}
	err = tx.QueryRow(ctx, `UPDATE admin_mcp_oauth_clients SET last_registered_at=clock_timestamp()
		WHERE issuer=$1 AND resource=$2 AND redirect_uris=ARRAY[$3::text]
		RETURNING client_id,redirect_uris,grant_types,scopes`, s.issuer, s.resource, client.RedirectURIs[0]).Scan(
		&existing.ID, &existing.RedirectURIs, &existing.GrantTypes, &existing.Scopes,
	)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err := s.reclaimUnclaimedClients(ctx, tx); err != nil {
		return nil, err
	}
	result, err := tx.Exec(ctx, `INSERT INTO admin_mcp_oauth_clients
		(issuer, resource, client_id, redirect_uris, grant_types, scopes) SELECT $1,$2,$3,$4,$5,$6
		WHERE (SELECT count(*) FROM admin_mcp_oauth_clients WHERE issuer=$1 AND resource=$2) < $7`,
		s.issuer, s.resource, client.ID, client.RedirectURIs, []string(client.GetGrantTypes()), client.Scopes, registrationCapacity)
	if err != nil {
		return nil, err
	}
	if result.RowsAffected() == 0 {
		return nil, ErrRegistrationCapacity
	}
	return copyClient(client), nil
}

func (s *Store) reclaimUnclaimedClients(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `SELECT client_id FROM admin_mcp_oauth_clients WHERE issuer=$1 AND resource=$2
		AND claimed_at IS NULL AND last_registered_at <= clock_timestamp() - make_interval(secs => $3)
		ORDER BY last_registered_at,client_id FOR UPDATE SKIP LOCKED`, s.issuer, s.resource, registrationGrace.Seconds())
	if err != nil {
		return err
	}
	clientIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(clientIDs) == 0 {
		return err
	}
	// Check references in a fresh statement once the client locks are held.
	// An authorization or token transaction takes a key-share lock before it
	// creates any new reference and cannot race the deletion.
	_, err = tx.Exec(ctx, `DELETE FROM admin_mcp_oauth_clients c WHERE c.issuer=$1 AND c.resource=$2
		AND c.client_id=ANY($3) AND c.claimed_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM admin_mcp_oauth_credentials a
			WHERE a.issuer=c.issuer AND a.resource=c.resource AND a.client_id=c.client_id
			AND NOT a.inactive AND a.expires_at>clock_timestamp())
		AND NOT EXISTS (SELECT 1 FROM admin_mcp_remote_grants g
			WHERE g.issuer=c.issuer AND g.resource=c.resource AND g.client_id=c.client_id
			AND g.revoked_at IS NULL AND g.expires_at>clock_timestamp())`, s.issuer, s.resource, clientIDs)
	return err
}

func (s *Store) markClientClaimed(ctx context.Context, tx pgx.Tx, clientID string) error {
	if s.staticClients[clientID] != nil {
		return nil
	}
	result, err := tx.Exec(ctx, `UPDATE admin_mcp_oauth_clients SET claimed_at=COALESCE(claimed_at, clock_timestamp())
		WHERE issuer=$1 AND resource=$2 AND client_id=$3`, s.issuer, s.resource, clientID)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return fosite.ErrInvalidClient
	}
	return nil
}

func (s *Store) validateClient(client *fosite.DefaultClient) error {
	if client == nil || client.ID == "" || len(client.ID) > 128 || !client.Public ||
		len(client.Secret) != 0 || len(client.RotatedSecrets) != 0 ||
		len(client.RedirectURIs) == 0 || !client.GetResponseTypes().ExactOne("code") ||
		!client.GetAudience().ExactOne(s.resource) || len(client.Scopes) == 0 {
		return errors.New("invalid remote OAuth public client")
	}
	grantTypes := client.GetGrantTypes()
	if !grantTypes.Has("authorization_code") || len(grantTypes) > 2 || slices.ContainsFunc(grantTypes, func(grant string) bool {
		return grant != "authorization_code" && grant != "refresh_token"
	}) {
		return errors.New("invalid remote OAuth public client grants")
	}
	return nil
}

func copyClient(client *fosite.DefaultClient) *fosite.DefaultClient {
	result := *client
	result.RedirectURIs = slices.Clone(client.RedirectURIs)
	result.GrantTypes = slices.Clone(client.GrantTypes)
	result.ResponseTypes = slices.Clone(client.ResponseTypes)
	result.Scopes = slices.Clone(client.Scopes)
	result.Audience = slices.Clone(client.Audience)
	return &result
}

func (s *Store) GetClient(ctx context.Context, id string) (fosite.Client, error) {
	tx, err := s.transaction(ctx)
	if err != nil {
		return nil, err
	}
	if client := s.staticClients[id]; client != nil {
		return copyClient(client), nil
	}
	client := &fosite.DefaultClient{ID: id, Public: true, ResponseTypes: []string{"code"}, Audience: []string{s.resource}}
	err = tx.QueryRow(ctx, `SELECT redirect_uris, grant_types, scopes FROM admin_mcp_oauth_clients
		WHERE issuer=$1 AND resource=$2 AND client_id=$3 FOR KEY SHARE`, s.issuer, s.resource, id).
		Scan(&client.RedirectURIs, &client.GrantTypes, &client.Scopes)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fosite.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return client, nil
}

func (*Store) ClientAssertionJWTValid(context.Context, string) error {
	return fosite.ErrInvalidClient
}

func (*Store) SetClientAssertionJWT(context.Context, string, time.Time) error {
	return fosite.ErrInvalidClient
}

// lockFamily serializes every credential write with other writes to the same grant.
// Call it before acquiring other durable grant locks in an endpoint transaction.
func (s *Store) lockFamily(ctx context.Context, tx pgx.Tx, id string) error {
	digest := sha256.Sum256([]byte(s.issuer + "\x00" + s.resource + "\x00" + id))
	key := int64(binary.BigEndian.Uint64(digest[:8]) & math.MaxInt64)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, key); err != nil {
		return fmt.Errorf("lock remote OAuth grant family: %w", err)
	}
	return nil
}
