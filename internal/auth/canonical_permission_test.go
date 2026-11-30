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
	err error
}

func (s *canonicalPermissionStore) HasPermission(context.Context, goauth.SubjectID, rbac.PermissionKey) (bool, error) {
	return false, s.err
}

func TestCanonicalSubjectPermissionPreservesBackendError(t *testing.T) {
	unavailable := errors.New("temporary role store outage")
	store := &canonicalPermissionStore{err: unavailable}
	service, err := rbac.New(store, nil)
	require.NoError(t, err)
	guard := &GuardService{permissionUseCase: NewRoleService(service)}
	const subject = "00000000-0000-4000-8000-000000000001"
	key := NewPermissionKey("products", "read")
	allowed, err := guard.CheckCanonicalSubjectPermission(t.Context(), subject, key)
	require.ErrorIs(t, err, unavailable)
	require.False(t, allowed)

	store.err = nil
	allowed, err = guard.CheckCanonicalSubjectPermission(t.Context(), subject, key)
	require.NoError(t, err)
	require.False(t, allowed)
}
