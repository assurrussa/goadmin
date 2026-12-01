//go:build integration

package mcp //nolint:testpackage // Reuse the real PostgreSQL grant fixture and catalogue snapshots.

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/host"
)

func TestRemoteOperationAuthorityPostgres(t *testing.T) {
	store, pool, owner, other := remoteGrantFixture(t)
	ctx := t.Context()
	const origin = "https://admin.example.test"
	const permission, role = "fixture.upload:update", "remote-upload-fixture"
	const seedRole = `WITH p AS (
		INSERT INTO auth_permissions(public_id,permission_key) VALUES($1,$2) RETURNING id
	), r AS (
		INSERT INTO auth_roles(public_id,slug,name) VALUES($3,$4,$4) RETURNING id
	), linked AS (
		INSERT INTO auth_role_permissions(role_id,permission_id) SELECT r.id,p.id FROM r,p RETURNING role_id
	)
	INSERT INTO auth_subject_roles(subject_id,role_id)
	SELECT actors.subject_id,linked.role_id FROM linked CROSS JOIN (VALUES ($5::uuid),($6::uuid)) AS actors(subject_id)`
	_, err := pool.Exec(ctx, seedRole, uuid.New(), permission, uuid.New(), role, owner.SubjectID, other.SubjectID)
	require.NoError(t, err)

	catalog, err := NewCatalog(origin)
	require.NoError(t, err)
	catalog.remote = &remoteHandler{issuer: origin + remoteIssuerPath, resource: origin + remoteResourcePath, grants: store}
	newEntry := func(id string) *catalogEntry {
		return &catalogEntry{
			operation:   OperationDescriptor{ID: id, Version: "1", Policy: PolicyDelegated, Scope: "One draft image"},
			permissions: []string{permission},
			handler:     &actionHandler{delegated: &DelegatedOperation{}},
		}
	}
	entry := newEntry("fixture.upload")
	otherEntry := newEntry("fixture.other-upload")
	catalog.entries["/agent/fixture/upload"] = entry
	catalog.entries["/agent/fixture/other-upload"] = otherEntry

	approve := func(client string, entry *catalogEntry) string {
		t.Helper()
		operation, err := remoteOperationFor(entry)
		require.NoError(t, err)
		grant, err := store.approve(ctx, catalog.remote.binding(client), owner, []remoteGrantOperation{operation}, time.Hour)
		require.NoError(t, err)
		return grant.ID.String()
	}
	originalGrant := approve("original-client", entry)
	otherGrant := approve("another-client", otherEntry)
	operationID := entry.operation.ID
	otherOperationID := otherEntry.operation.ID

	require.NoError(t, catalog.RequireRemoteOperationGrant(ctx, owner, originalGrant, operationID))
	require.NoError(t, catalog.RequireRemoteOperationGrant(ctx, owner, otherGrant, otherOperationID))
	spoofed := host.Actor{AdminID: owner.AdminID, SubjectID: other.SubjectID}
	for _, wrong := range []host.Actor{other, spoofed} {
		require.ErrorIs(t, catalog.RequireRemoteOperationGrant(ctx, wrong, originalGrant, operationID), host.ErrReadSessionDenied)
	}
	require.ErrorIs(t, catalog.RequireRemoteOperationGrant(ctx, owner, originalGrant, otherOperationID), host.ErrReadSessionDenied)
	require.ErrorIs(t, catalog.RequireRemoteOperationGrant(ctx, owner, otherGrant, operationID), host.ErrReadSessionDenied)

	original := entry.operation
	versionChanged, scopeChanged := original, original
	versionChanged.Version = "2"
	scopeChanged.Scope = "All draft images"
	for _, changed := range []OperationDescriptor{versionChanged, scopeChanged} {
		entry.operation = changed
		require.ErrorIs(t, catalog.RequireRemoteOperationGrant(ctx, owner, originalGrant, operationID), host.ErrReadSessionDenied)
	}
	entry.operation = original
	require.NoError(t, store.tx.RunInTx(ctx, func(txCtx context.Context) error {
		return catalog.RequireRemoteOperationGrant(txCtx, owner, originalGrant, operationID)
	}))

	_, err = pool.Exec(ctx, "DELETE FROM auth_subject_roles WHERE subject_id=$1", owner.SubjectID)
	require.NoError(t, err)
	require.ErrorIs(t, catalog.RequireRemoteOperationGrant(ctx, owner, originalGrant, operationID), host.ErrReadSessionDenied)
	_, err = pool.Exec(ctx, "INSERT INTO auth_subject_roles(subject_id,role_id) SELECT $1,id FROM auth_roles WHERE slug=$2",
		owner.SubjectID, role)
	require.NoError(t, err)
	require.NoError(t, catalog.RequireRemoteOperationGrant(ctx, owner, originalGrant, operationID))

	revoked, err := store.revoke(ctx, uuid.MustParse(originalGrant), owner)
	require.NoError(t, err)
	require.True(t, revoked)
	require.ErrorIs(t, catalog.RequireRemoteOperationGrant(ctx, owner, originalGrant, operationID), host.ErrReadSessionDenied)
	require.NoError(t, catalog.RequireRemoteOperationGrant(ctx, owner, otherGrant, otherOperationID))
}
