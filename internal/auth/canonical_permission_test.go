package auth //nolint:testpackage // Exercise the error-bearing canonical permission path behind the boolean guard.

import (
	"context"
	"errors"
	"testing"

	"github.com/assurrussa/goauth"
	"github.com/assurrussa/goauth/rbac"
	"github.com/stretchr/testify/require"
)

type canonicalPermissionStore struct {
	rbac.Store
	rbac.ManagementStore
	permissionErr error
	rolesErr      error
	roles         []rbac.Role
}

func (s *canonicalPermissionStore) HasPermission(context.Context, goauth.SubjectID, rbac.PermissionKey) (bool, error) {
	return false, s.permissionErr
}

func (s *canonicalPermissionStore) ListSubjectRoles(context.Context, goauth.SubjectID) ([]rbac.Role, error) {
	return s.roles, s.rolesErr
}

func TestCanonicalSubjectPermissionPreservesBackendError(t *testing.T) {
	unavailable := errors.New("temporary role store outage")
	store := &canonicalPermissionStore{permissionErr: unavailable}
	service, err := rbac.New(store, nil)
	require.NoError(t, err)
	roles := NewRoleService(service)
	guard, err := NewGuardService(MustListSubjectRolesUseCase(roles), roles, nil)
	require.NoError(t, err)
	const subject = "00000000-0000-4000-8000-000000000001"
	key := NewPermissionKey("products", "read")
	allowed, err := guard.CheckCanonicalSubjectPermission(t.Context(), subject, key)
	require.ErrorIs(t, err, unavailable)
	require.False(t, allowed)

	store.permissionErr, store.rolesErr = nil, unavailable
	allowed, err = guard.CheckCanonicalSubjectPermission(t.Context(), subject, key)
	require.ErrorIs(t, err, unavailable)
	require.False(t, allowed)

	store.rolesErr = nil
	allowed, err = guard.CheckCanonicalSubjectPermission(t.Context(), subject, key)
	require.NoError(t, err)
	require.False(t, allowed)

	store.roles = []rbac.Role{{Slug: "SUPER_ADMIN"}}
	require.True(t, guard.SubjectGuardCheck(t.Context(), subject, key))
	allowed, err = guard.CheckCanonicalSubjectPermission(t.Context(), subject, key)
	require.NoError(t, err)
	require.True(t, allowed, "super admin does not need an explicit grant for read access")

	preview := WithRolePreview(t.Context(), map[PermissionKey]bool{NewPermissionKey("requests", "read"): true})
	require.False(t, guard.SubjectGuardCheck(preview, subject, key))
	allowed, err = guard.CheckCanonicalSubjectPermission(preview, subject, key)
	require.NoError(t, err)
	require.False(t, allowed)
}
