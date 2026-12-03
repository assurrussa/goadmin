//go:build integration

package host //nolint:testpackage // Exercises assembled browser routes and the canonical RBAC adapter.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/assurrussa/goauth"
	"github.com/assurrussa/goauth/rbac"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/bootstrap"
	"github.com/assurrussa/goadmin/internal/identity"
)

type searchFixture struct{ provider SearchProvider }

func (f searchFixture) Descriptor() FeatureDescriptor {
	return FeatureDescriptor{Key: "consumer.search", Permissions: []PermissionKey{f.provider.PermissionKey}}
}

func (f searchFixture) Build(Menu) ExtensionBuilder {
	return func(*App) (*Extension, error) {
		return NewExtension().WithSearchProviders(f.provider), nil
	}
}

func TestAssemblyRecordSearchUsesCurrentPermission(t *testing.T) {
	cfg, deps := assemblyFixture(t)
	cfg.Auth.NotificationDelivery = goauth.NotificationDeliveryDisabled
	cfg.AuthorizationCache = &AuthorizationCacheConfig{RefreshInterval: time.Hour, MaxAge: 2 * time.Hour}
	// Populate the database before the runtime with a cache takes its snapshot.
	seed, err := NewAuthAdapter(AuthAdapterConfig{
		Database: deps.Database, TxManager: NewTxManager(deps.Database), Runtime: cfg.Auth,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, seed.Close()) })
	account, err := seed.Runtime().ProvisionTrustedLocalAccount(t.Context(), goauth.RegisterRequest{
		Email: "record-search-operator@example.test", Password: assemblyPassword,
	})
	require.NoError(t, err)
	_, err = seed.admins.ProvisionAccount(t.Context(), account, identity.NewUserID())
	require.NoError(t, err)
	roles, err := seed.Runtime().RBAC(nil)
	require.NoError(t, err)
	permission, err := roles.UpsertPermission(t.Context(), rbac.Permission{Key: "reports:read"})
	require.NoError(t, err)
	assignment, err := roles.UpsertRole(t.Context(), rbac.Role{Slug: "reports-reader", Name: "Reports reader"})
	require.NoError(t, err)
	require.NoError(t, roles.ReplaceRolePermissions(t.Context(), assignment.ID, []rbac.PermissionKey{permission.Key}))
	require.NoError(t, roles.ReplaceSubjectRoles(t.Context(), account.Subject.ID, []int64{assignment.ID}))

	key := NewPermissionKey("reports", "read")
	var calls atomic.Int32
	provider := SearchProvider{
		Key: "consumer.reports", Title: SearchText{Text: "Searchable reports"},
		PermissionKey: key,
		Search: func(context.Context, Actor, string, int) ([]SearchItem, error) {
			calls.Add(1)
			return []SearchItem{{Key: "weekly", Title: "Weekly report", Href: "/reports/weekly"}}, nil
		},
	}
	runtime, err := New(t.Context(), cfg, deps, FeatureModule(searchFixture{provider}))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, runtime.Close()) })
	require.True(t, runtime.Auth.inner.Roles().AuthorizationCacheEnabled())

	cookies := map[string]*http.Cookie{}
	response, body := assemblyGet(t, runtime, "/auth/login", cookies)
	require.Equal(t, http.StatusOK, response.StatusCode, string(body))
	var page assemblyPage
	require.NoError(t, json.Unmarshal(body, &page))
	var capabilities map[string]bool
	require.NoError(t, json.Unmarshal(page.Props["adminCapabilities"], &capabilities))
	require.True(t, capabilities["recordSearch"])
	post := func(path, input string) string {
		t.Helper()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, assemblyAdminOrigin+path, strings.NewReader(input))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", assemblyAdminOrigin)
		if path == "/auth/login" {
			request.Header.Set("X-Inertia", "true")
		} else {
			request.Header.Set("Accept", "application/json")
			request.Header.Set("X-Requested-With", "XMLHttpRequest")
		}
		require.NotNil(t, cookies["csrf_token"])
		request.Header.Set("X-CSRF-Token", cookies["csrf_token"].Value)
		response, body := assemblyRequest(t, runtime, request, cookies)
		if path == "/auth/login" {
			require.Contains(t, []int{http.StatusFound, http.StatusSeeOther}, response.StatusCode, string(body))
		} else {
			require.Equal(t, http.StatusOK, response.StatusCode, "location=%q, body=%s", response.Header.Get("Location"), body)
			require.Equal(t, "no-store", response.Header.Get("Cache-Control"))
		}
		return string(body)
	}
	post("/auth/login", `{"email":"record-search-operator@example.test","password":"`+assemblyPassword+`"}`)
	response, body = assemblyGet(t, runtime, "/auth/profile", cookies)
	require.Equal(t, http.StatusOK, response.StatusCode, "location=%q, body=%s", response.Header.Get("Location"), body)
	require.Contains(t, string(body), "record-search-operator@example.test")
	canonical, err := runtime.Auth.SubjectPermissionChecker(DiscardLogger())
	require.NoError(t, err)
	require.NoError(t, canonical.CheckPermission(t.Context(), account.Subject.ID.String(), key))
	require.Contains(t, post(bootstrap.RecordSearchPath, `{"query":"weekly"}`), "Weekly report")
	require.EqualValues(t, 1, calls.Load())

	// An external commit does not invalidate this process's authorization cache.
	_, err = seed.Runtime().Database().ExecContext(t.Context(),
		`DELETE FROM auth_role_permissions WHERE role_id = $1 AND permission_id = $2`, assignment.ID, permission.ID)
	require.NoError(t, err)
	require.NoError(t, canonical.CheckPermission(t.Context(), account.Subject.ID.String(), key), "cached grant remains")
	require.JSONEq(t, `{"groups":[],"partial":false}`, post(bootstrap.RecordSearchPath, `{"query":"weekly"}`))
	require.EqualValues(t, 1, calls.Load())
}
