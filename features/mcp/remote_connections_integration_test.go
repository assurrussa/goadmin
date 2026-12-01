//go:build integration

package mcp //nolint:testpackage // Exercise durable browser grants and OAuth credentials in one transaction.

import (
	"context"
	"testing"
	"time"

	"github.com/ory/fosite"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/features/mcp/internal/remoteoauth"
	"github.com/assurrussa/goadmin/host"
)

func TestRemoteCatalogPostgresOwnerExpiryAndAtomicRevocation(t *testing.T) {
	grants, pool, owner, other := remoteGrantFixture(t)
	ctx := t.Context()
	binding, operation := remoteGrantInput()
	client := remotePublicClient(binding.Resource, binding.ClientID, "https://chatgpt.com/connector/oauth/synthetic")
	store, err := remoteoauth.NewStore(grants.tx, binding.Issuer, binding.Resource, client)
	require.NoError(t, err)
	h := &remoteHandler{issuer: binding.Issuer, resource: binding.Resource, grants: grants, store: store}
	grant, err := grants.approve(ctx, binding, owner, []remoteGrantOperation{operation}, time.Hour)
	require.NoError(t, err)
	expired, err := grants.approve(ctx, binding, owner, []remoteGrantOperation{operation}, time.Hour)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE admin_mcp_remote_grants SET created_at=clock_timestamp()-interval '2 hours',
		expires_at=clock_timestamp()-interval '1 hour' WHERE id=$1`, expired.ID)
	require.NoError(t, err)
	wider := binding
	wider.Resource += "-other"
	unrelated, err := grants.approve(ctx, wider, owner, []remoteGrantOperation{operation}, time.Hour)
	require.NoError(t, err)

	session := &fosite.DefaultSession{Subject: owner.SubjectID}
	for _, kind := range []fosite.TokenType{fosite.AuthorizeCode, fosite.AccessToken, fosite.RefreshToken} {
		session.SetExpiresAt(kind, grant.ExpiresAt)
	}
	request := &fosite.Request{
		ID: grant.ID.String(), Client: client, Session: session,
		RequestedAt: grant.CreatedAt, GrantedAudience: fosite.Arguments{binding.Resource},
	}
	err = store.RunInTx(ctx, func(ctx context.Context) error {
		if err := store.CreateAuthorizeCodeSession(ctx, "synthetic-code-signature", request); err != nil {
			return err
		}
		if err := store.CreatePKCERequestSession(ctx, "synthetic-pkce-signature", request); err != nil {
			return err
		}
		if err := store.CreateAccessTokenSession(ctx, "synthetic-access-signature", request); err != nil {
			return err
		}
		return store.CreateRefreshTokenSession(ctx, "synthetic-refresh-signature", "synthetic-access-signature", request)
	})
	require.NoError(t, err)
	assertCredentials := func(active int) {
		t.Helper()
		var current, total int
		err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE NOT inactive), count(*)
			FROM admin_mcp_oauth_credentials WHERE request_id=$1`, grant.ID).Scan(&current, &total)
		require.NoError(t, err)
		require.Equal(t, 4, total)
		require.Equal(t, active, current)
	}

	connections, err := h.catalogConnections(ctx, owner)
	require.NoError(t, err)
	require.Equal(t, []catalogConnection{{ID: grant.ID.String(), Kind: "oauth", ExpiresAt: grant.ExpiresAt}}, connections)
	connections, err = h.catalogConnections(ctx, other)
	require.NoError(t, err)
	require.Empty(t, connections)
	require.ErrorIs(t, h.revokeCatalogConnection(ctx, other, grant.ID.String()), errRemoteGrantUnavailable)
	require.ErrorIs(t, h.revokeCatalogConnection(ctx, owner, unrelated.ID.String()), errRemoteGrantUnavailable)
	require.ErrorIs(t, h.revokeCatalogConnection(ctx, owner, "invalid"), errRemoteGrantUnavailable)
	assertCredentials(4)

	// The browser lookup found the exact owner, but durable revoke aborts once
	// the canonical actor is no longer active. The credential edits roll back.
	_, err = pool.Exec(ctx, `UPDATE auth_subjects SET status='suspended' WHERE id=$1`, owner.SubjectID)
	require.NoError(t, err)
	require.ErrorIs(t, h.revokeCatalogConnection(ctx, owner, grant.ID.String()), errRemoteGrantUnavailable)
	assertCredentials(4)
	_, err = pool.Exec(ctx, `UPDATE auth_subjects SET status='active' WHERE id=$1`, owner.SubjectID)
	require.NoError(t, err)
	spoofed := host.Actor{AdminID: owner.AdminID, SubjectID: other.SubjectID}
	_, err = h.catalogConnections(ctx, spoofed)
	require.ErrorIs(t, err, errRemoteGrantUnavailable)

	require.NoError(t, h.revokeCatalogConnection(ctx, owner, grant.ID.String()))
	assertCredentials(0)
	_, err = grants.lookup(ctx, grant.ID, binding)
	require.ErrorIs(t, err, errRemoteGrantUnavailable)
	_, err = grants.lookup(ctx, unrelated.ID, wider)
	require.NoError(t, err)
	connections, err = h.catalogConnections(ctx, owner)
	require.NoError(t, err)
	require.Empty(t, connections)
}
