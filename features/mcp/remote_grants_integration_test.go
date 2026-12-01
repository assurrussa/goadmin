//go:build integration

package mcp //nolint:testpackage // Exercise package-private grant storage against PostgreSQL.

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	pgstore "github.com/assurrussa/outbox/backends/pgsql/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/host"
	"github.com/assurrussa/goadmin/tests"
)

func remoteGrantFixture(t *testing.T) (store remoteGrantStore, pool *pgxpool.Pool, owner, other host.Actor) {
	t.Helper()
	db, _, cleanup := tests.PrepareDB(t.Context(), t, "MCPRemoteGrants")
	t.Cleanup(func() { cleanup(context.Background()) })
	pool = db.DB().Pool()
	newActor := func() host.Actor {
		t.Helper()
		actor := host.Actor{SubjectID: uuid.NewString()}
		const seed = `WITH s AS (INSERT INTO auth_subjects(id,status,created_at,updated_at)
			VALUES($1,'active',NOW(),NOW()) RETURNING id)
			INSERT INTO administrations(subject_id,uuid) SELECT id,$2 FROM s RETURNING id`
		require.NoError(t, pool.QueryRow(t.Context(), seed, actor.SubjectID, uuid.New()).Scan(&actor.AdminID))
		return actor
	}
	return remoteGrantStore{tx: host.NewTxManager(db)}, pool, newActor(), newActor()
}

func remoteGrantInput() (remoteGrantBinding, remoteGrantOperation) {
	return remoteGrantBinding{
		Issuer: "https://admin.example.test/oauth", Resource: "https://admin.example.test/mcp",
		ClientID: "public-chatgpt-client",
	}, remoteGrantOperation{
		ID: "starter.products-update", Version: "2", Policy: PolicyDelegated,
		Fingerprint: sha256.Sum256([]byte("operation v2, update draft only")),
	}
}

func TestRemoteGrantPostgresExactBindingAndCurrentActor(t *testing.T) {
	store, pool, actor, other := remoteGrantFixture(t)
	ctx := t.Context()
	binding, operation := remoteGrantInput()
	spoofed := host.Actor{AdminID: actor.AdminID, SubjectID: other.SubjectID}
	_, err := store.approve(ctx, binding, spoofed, []remoteGrantOperation{operation}, time.Hour)
	require.ErrorIs(t, err, errRemoteGrantUnavailable)
	_, err = store.approve(ctx, binding, actor, []remoteGrantOperation{operation}, remoteGrantMaxLifetime+time.Second)
	require.ErrorIs(t, err, errRemoteGrantInvalid)
	_, err = store.approve(ctx, binding, actor, []remoteGrantOperation{operation, operation}, time.Hour)
	require.ErrorIs(t, err, errRemoteGrantInvalid)

	grant, err := store.approve(ctx, binding, actor, []remoteGrantOperation{operation}, remoteGrantMaxLifetime)
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, grant.ID)
	require.Equal(t, remoteGrantMaxLifetime, grant.ExpiresAt.Sub(grant.CreatedAt))
	newStore := remoteGrantStore{tx: store.tx}
	stored, err := newStore.lookup(ctx, grant.ID, binding)
	require.NoError(t, err)
	require.Equal(t, grant, stored)

	for _, wrong := range []remoteGrantBinding{
		{Issuer: binding.Issuer + "-different", Resource: binding.Resource, ClientID: binding.ClientID},
		{Issuer: binding.Issuer, Resource: binding.Resource + "-different", ClientID: binding.ClientID},
		{Issuer: binding.Issuer, Resource: binding.Resource, ClientID: binding.ClientID + "-different"},
	} {
		_, err := store.lookup(ctx, grant.ID, wrong)
		require.ErrorIs(t, err, errRemoteGrantUnavailable)
	}
	changedVersion, changedPolicy, changedFingerprint := operation, operation, operation
	changedVersion.Version = "3"
	changedPolicy.Policy = PolicyConfirmed
	changedFingerprint.Fingerprint = sha256.Sum256([]byte("broader schema"))
	require.ErrorIs(t, store.admit(ctx, grant.ID, binding, actor, operation), errRemoteGrantUnavailable)
	require.NoError(t, store.tx.RunInTx(ctx, func(ctx context.Context) error {
		require.NoError(t, store.admit(ctx, grant.ID, binding, actor, operation))
		require.ErrorIs(t, store.admit(ctx, grant.ID, binding, spoofed, operation), errRemoteGrantUnavailable)
		for _, changed := range []remoteGrantOperation{changedVersion, changedPolicy, changedFingerprint} {
			require.ErrorIs(t, store.admit(ctx, grant.ID, binding, actor, changed), errRemoteGrantUnavailable)
		}
		return nil
	}))
	_, err = pool.Exec(ctx, `UPDATE auth_subjects SET status='suspended' WHERE id=$1`, actor.SubjectID)
	require.NoError(t, err)
	_, err = store.lookup(ctx, grant.ID, binding)
	require.ErrorIs(t, err, errRemoteGrantUnavailable)
	require.NoError(t, store.revokeBound(ctx, grant.ID, binding))
	_, err = pool.Exec(ctx, `UPDATE auth_subjects SET status='active' WHERE id=$1`, actor.SubjectID)
	require.NoError(t, err)
	_, err = store.lookup(ctx, grant.ID, binding)
	require.ErrorIs(t, err, errRemoteGrantUnavailable)
}

func TestRemoteGrantPostgresRevocationAndRollback(t *testing.T) {
	store, _, actor, other := remoteGrantFixture(t)
	ctx := t.Context()
	binding, operation := remoteGrantInput()
	abort := errors.New("rollback remote grant fixture")
	var created remoteGrant
	err := store.tx.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		created, err = store.approve(ctx, binding, actor, []remoteGrantOperation{operation}, time.Hour)
		require.NoError(t, err)
		return abort
	})
	require.ErrorIs(t, err, abort)
	_, err = store.lookup(ctx, created.ID, binding)
	require.ErrorIs(t, err, errRemoteGrantUnavailable)

	grant, err := store.approve(ctx, binding, actor, []remoteGrantOperation{operation}, time.Hour)
	require.NoError(t, err)
	spoofed := host.Actor{AdminID: actor.AdminID, SubjectID: other.SubjectID}
	for _, wrong := range []host.Actor{other, spoofed} {
		revoked, err := store.revoke(ctx, grant.ID, wrong)
		require.NoError(t, err)
		require.False(t, revoked)
	}
	wrongClient := binding
	wrongClient.ClientID += "-other"
	require.NoError(t, store.revokeBound(ctx, grant.ID, wrongClient))
	_, err = store.lookup(ctx, grant.ID, binding)
	require.NoError(t, err)

	err = store.tx.RunInTx(ctx, func(ctx context.Context) error {
		require.NoError(t, store.revokeBound(ctx, grant.ID, binding))
		_, err := store.lookup(ctx, grant.ID, binding)
		require.ErrorIs(t, err, errRemoteGrantUnavailable)
		return abort
	})
	require.ErrorIs(t, err, abort)
	_, err = store.lookup(ctx, grant.ID, binding)
	require.NoError(t, err)
	revoked, err := store.revoke(ctx, grant.ID, actor)
	require.NoError(t, err)
	require.True(t, revoked)
	_, err = store.lookup(ctx, grant.ID, binding)
	require.ErrorIs(t, err, errRemoteGrantUnavailable)
	revoked, err = store.revoke(ctx, grant.ID, actor)
	require.NoError(t, err)
	require.False(t, revoked)
}

func TestRemoteGrantPostgresExpiryAfterWait(t *testing.T) {
	store, pool, actor, _ := remoteGrantFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	binding, operation := remoteGrantInput()
	grant, err := store.approve(ctx, binding, actor, []remoteGrantOperation{operation}, time.Hour)
	require.NoError(t, err)

	blocker, err := pool.Begin(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = blocker.Rollback(context.Background()) })
	var deadline time.Time
	require.NoError(t, blocker.QueryRow(ctx, `UPDATE admin_mcp_remote_grants
		SET expires_at=clock_timestamp()+interval '100 milliseconds' WHERE id=$1 RETURNING expires_at`,
		grant.ID).Scan(&deadline))

	pid := make(chan int, 1)
	done := make(chan error, 1)
	go func() {
		done <- store.tx.RunInTx(ctx, func(ctx context.Context) error {
			var id int
			if err := pgstore.GetTx(ctx).QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&id); err != nil {
				return err
			}
			pid <- id
			return store.admit(ctx, grant.ID, binding, actor, operation)
		})
	}()
	var blockedPID int
	select {
	case blockedPID = <-pid:
	case err := <-done:
		t.Fatalf("mutation admission finished before awaiting row lock: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	require.Eventually(t, func() bool {
		var blocked bool
		err := blocker.QueryRow(ctx, "SELECT cardinality(pg_blocking_pids($1))>0", blockedPID).Scan(&blocked)
		return err == nil && blocked
	}, 3*time.Second, 5*time.Millisecond)
	const waitUntilExpired = `SELECT pg_sleep(GREATEST(0, EXTRACT(EPOCH FROM ($1::timestamptz-clock_timestamp()))) + 0.005)`
	_, err = blocker.Exec(ctx, waitUntilExpired, deadline)
	require.NoError(t, err)
	require.NoError(t, blocker.Commit(ctx))
	select {
	case err := <-done:
		require.ErrorIs(t, err, errRemoteGrantUnavailable)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	_, err = store.lookup(ctx, grant.ID, binding)
	require.ErrorIs(t, err, errRemoteGrantUnavailable)
}

func TestRemoteConsentPostgresOneUseExactBindingAndRollback(t *testing.T) {
	store, pool, actor, other := remoteGrantFixture(t)
	ctx := t.Context()
	const session = "original-browser-auth-session"
	fingerprint := sha256.Sum256([]byte("original OAuth request fixture"))
	otherFingerprint := sha256.Sum256([]byte("different redirect fixture"))
	id, err := store.startConsent(ctx, actor, session, fingerprint)
	require.NoError(t, err)
	var sessionDigest []byte
	const selectDigest = `SELECT session_digest FROM admin_mcp_remote_consent WHERE id=$1`
	require.NoError(t, pool.QueryRow(ctx, selectDigest, id).Scan(&sessionDigest))
	digest := sha256.Sum256([]byte(session))
	require.Equal(t, digest[:], sessionDigest)

	require.ErrorIs(t, store.consumeConsent(ctx, id, actor, session, fingerprint), errRemoteGrantUnavailable)
	require.NoError(t, store.tx.RunInTx(ctx, func(ctx context.Context) error {
		require.ErrorIs(t, store.consumeConsent(ctx, id, other, session, fingerprint), errRemoteGrantUnavailable)
		require.ErrorIs(t, store.consumeConsent(ctx, id, actor, "other session", fingerprint), errRemoteGrantUnavailable)
		require.ErrorIs(t, store.consumeConsent(ctx, id, actor, session, otherFingerprint), errRemoteGrantUnavailable)
		return nil
	}))

	abort := errors.New("rollback consent fixture")
	err = store.tx.RunInTx(ctx, func(ctx context.Context) error {
		require.NoError(t, store.consumeConsent(ctx, id, actor, session, fingerprint))
		return abort
	})
	require.ErrorIs(t, err, abort)
	require.NoError(t, store.tx.RunInTx(ctx, func(ctx context.Context) error {
		return store.consumeConsent(ctx, id, actor, session, fingerprint)
	}))
	err = store.tx.RunInTx(ctx, func(ctx context.Context) error {
		return store.consumeConsent(ctx, id, actor, session, fingerprint)
	})
	require.ErrorIs(t, err, errRemoteGrantUnavailable)

	expired, err := store.startConsent(ctx, actor, session, fingerprint)
	require.NoError(t, err)
	const expireConsent = `UPDATE admin_mcp_remote_consent SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`
	_, err = pool.Exec(ctx, expireConsent, expired)
	require.NoError(t, err)
	err = store.tx.RunInTx(ctx, func(ctx context.Context) error {
		return store.consumeConsent(ctx, expired, actor, session, fingerprint)
	})
	require.ErrorIs(t, err, errRemoteGrantUnavailable)
	_, err = store.startConsent(ctx, actor, session, fingerprint)
	require.NoError(t, err)
	var exists bool
	const selectExists = `SELECT EXISTS(SELECT 1 FROM admin_mcp_remote_consent WHERE id=$1)`
	require.NoError(t, pool.QueryRow(ctx, selectExists, expired).Scan(&exists))
	require.False(t, exists)
}
