//go:build integration

package mcp //nolint:testpackage // Exercise PostgreSQL CAS and the authenticated owner's namespace.

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/host"
	"github.com/assurrussa/goadmin/internal/adminpreferences"
	"github.com/assurrussa/goadmin/tests"
)

func TestPermissionTemplatePostgresIsolationAndCAS(t *testing.T) {
	db, _, cleanup := tests.PrepareDB(t.Context(), t, "MCPPermissionTemplates")
	t.Cleanup(func() { cleanup(context.Background()) })
	owner := func() host.Actor {
		t.Helper()
		subject := uuid.NewString()
		const sql = `WITH s AS (INSERT INTO auth_subjects(id,status,created_at,updated_at) VALUES($1,'active',NOW(),NOW()) RETURNING id)
		INSERT INTO administrations(subject_id,uuid) SELECT id,$2 FROM s RETURNING id`
		actor := host.Actor{SubjectID: subject}
		require.NoError(t, db.DB().Pool().QueryRow(t.Context(), sql, subject, uuid.New()).Scan(&actor.AdminID))
		return actor
	}
	actor, other := owner(), owner()
	const origin = "https://admin.example.test"
	s := newPermissionTemplateStore(db.DB(), origin, templateNative)
	read := OperationDescriptor{ID: "catalog.read", Policy: PolicyRead, Version: "1"}
	available := map[string]OperationDescriptor{read.ID: read}
	change := templateChange{Action: "create", Name: "Daily", Operations: []templateOperation{snapshotOperation(read)}}
	p, err := s.change(t.Context(), actor, change, available)
	require.NoError(t, err)
	require.EqualValues(t, 1, p.Version)
	storeAfterRestart := newPermissionTemplateStore(db.DB(), origin, templateNative)
	stored, err := storeAfterRestart.load(t.Context(), actor)
	require.NoError(t, err)
	require.Equal(t, p, stored)
	legacyDigest := sha256.Sum256([]byte(origin + "\x00" + actor.SubjectID))
	require.Equal(t, fmt.Sprintf("mcp.templates.%x", legacyDigest), s.namespace(actor))

	remote := newPermissionTemplateStore(db.DB(), origin, templateRemote)
	emptyRemote, err := remote.load(t.Context(), actor)
	require.NoError(t, err)
	require.Zero(t, emptyRemote.Version)
	require.Empty(t, emptyRemote.Templates)
	remoteSaved, err := remote.change(t.Context(), actor, change, available)
	require.NoError(t, err)
	require.EqualValues(t, 1, remoteSaved.Version)
	remoteAfterRestart := newPermissionTemplateStore(db.DB(), origin, templateRemote)
	remoteStored, err := remoteAfterRestart.load(t.Context(), actor)
	require.NoError(t, err)
	require.Equal(t, remoteSaved, remoteStored)
	stored, err = storeAfterRestart.load(t.Context(), actor)
	require.NoError(t, err)
	require.Equal(t, p, stored)

	id := p.Templates[0].ID
	_, err = s.change(t.Context(), other, templateChange{Action: "delete", ID: id}, available)
	require.ErrorIs(t, err, errTemplateMissing)
	for _, isolated := range []struct {
		store permissionTemplateStore
		actor host.Actor
	}{
		{s, other},
		{s, host.Actor{AdminID: actor.AdminID, SubjectID: uuid.NewString()}},
		{newPermissionTemplateStore(db.DB(), "https://another.example.test", templateNative), actor},
	} {
		empty, err := isolated.store.load(t.Context(), isolated.actor)
		require.NoError(t, err)
		require.Empty(t, empty.Templates)
	}
	_, err = s.change(t.Context(), actor, templateChange{Action: "rename", Version: 1, ID: id, Name: "New name"}, available)
	require.NoError(t, err)
	_, err = storeAfterRestart.change(t.Context(), actor, templateChange{Action: "delete", Version: 1, ID: id}, available)
	require.ErrorIs(t, err, adminpreferences.ErrConflict)
}
