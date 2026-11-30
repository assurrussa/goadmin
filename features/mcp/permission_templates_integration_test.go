//go:build integration

package mcp //nolint:testpackage // Exercise PostgreSQL CAS and the authenticated owner's namespace.

import (
	"context"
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
	s := newPermissionTemplateStore(db.DB(), origin)
	read := OperationDescriptor{ID: "catalog.read", Policy: PolicyRead, Version: "1"}
	available := map[string]OperationDescriptor{read.ID: read}
	change := templateChange{Action: "create", Name: "Daily", Operations: []templateOperation{snapshotOperation(read)}}
	p, err := s.change(t.Context(), actor, change, available)
	require.NoError(t, err)
	require.EqualValues(t, 1, p.Version)
	storeAfterRestart := newPermissionTemplateStore(db.DB(), origin)
	stored, err := storeAfterRestart.load(t.Context(), actor)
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
		{newPermissionTemplateStore(db.DB(), "https://another.example.test"), actor},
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
