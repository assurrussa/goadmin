package bootstrap //nolint:testpackage // Exercises the core search route and browser middleware together.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gofiber/fiber/v3"
	fibersession "github.com/gofiber/fiber/v3/middleware/session"
	"github.com/stretchr/testify/require"

	adminconfig "github.com/assurrussa/goadmin/config"
	"github.com/assurrussa/goadmin/infrastructure/core/menu"
	adminmiddleware "github.com/assurrussa/goadmin/infrastructure/core/middlewares"
	"github.com/assurrussa/goadmin/infrastructure/fiber/middlewares"
	integrationroles "github.com/assurrussa/goadmin/internal/auth"
	csrfservice "github.com/assurrussa/goadmin/internal/csrf"
	"github.com/assurrussa/goadmin/internal/recordsearch"
)

type recordSearchCheck func(context.Context, string, integrationroles.PermissionKey) (bool, error)

func (check recordSearchCheck) CheckCanonicalSubjectPermission(
	ctx context.Context, subject string, key integrationroles.PermissionKey,
) (bool, error) {
	return check(ctx, subject, key)
}

func TestRecordSearchBrowserSessionAndRolePreview(t *testing.T) {
	store := fibersession.NewStore()
	fixture := newRealtimeLogoutFixture(t, store)
	csrf := newTestCSRFService(t)
	cfg := adminconfig.Config{Domain: testAdminDomain, DomainURL: "https://" + testAdminDomain, CSRFTokenName: testCSRFToken}
	deps := Dependencies{System: SystemDependencies{AdminAuthService: fixture.service, CSRF: csrf, SessionStore: store}}
	deps.Repos.RolesService = &previewOwner{owner: true}
	deps.Repos.RolesManager = &previewRoles{}
	fixture.app.Get("/auth/session/maintain", sessionMaintenanceHandler(deps, cfg))
	cookies, epoch := recordSearchLogin(t, fixture.app, cfg.DomainURL)
	var csrfToken string
	for _, cookie := range cookies {
		if cookie.Name == testCSRFToken {
			csrfToken = cookie.Value
		}
	}
	require.NotEmpty(t, csrfToken)

	var usersCalls, adminsCalls atomic.Int32
	provider := func(domain string, calls *atomic.Int32) recordsearch.Provider {
		return recordsearch.Provider{
			Key: domain, Title: recordsearch.Text{Text: domain},
			PermissionKey: integrationroles.NewPermissionKey(integrationroles.PermissionDomain(domain), "read"),
			Search: func(_ context.Context, actor recordsearch.Actor, query string, limit int) ([]recordsearch.Item, error) {
				if actor.AdminID != fixture.admin.ID || actor.SubjectID != fixture.admin.SubjectID.String() ||
					query != "Лампа" || limit != 5 {
					return nil, errors.New("unexpected provider context")
				}
				calls.Add(1)
				return []recordsearch.Item{{Key: "1", Title: domain, Href: "/" + domain + "/1"}}, nil
			},
		}
	}
	registry, err := recordsearch.New([]recordsearch.Provider{provider("users", &usersCalls), provider("admins", &adminsCalls)})
	require.NoError(t, err)
	t.Cleanup(registry.Close)
	check := recordSearchCheck(func(ctx context.Context, subject string, key integrationroles.PermissionKey) (bool, error) {
		if subject != fixture.admin.SubjectID.String() {
			return false, errors.New("unexpected canonical subject")
		}
		return integrationroles.RolePreviewAllows(ctx, key), nil
	})
	inertia, _, err := initInertia(t.Context(), cfg, deps, menu.Menu{})
	require.NoError(t, err)
	app := fiber.New(fiber.Config{ErrorHandler: sessionMaintenanceErrorHandler(inertia.MiddlewareErrorListener())})
	var accessLogs bytes.Buffer
	app.Use(middlewares.NewRequestLogger(middlewares.RequestLoggerConfig{Stream: &accessLogs}))
	app.Use(adminmiddleware.AuthAdminMiddleware(fixture.service, testCSRFToken), adminmiddleware.IsNotAuthAdminMiddleware())
	app.Use(inertia.Middleware(), rolePreviewMiddleware(deps))
	app.Post(RecordSearchPath, recordSearchHandler(registry, check))
	app.Post("/record-search-test/write", func(c fiber.Ctx) error { return c.SendStatus(http.StatusNoContent) })

	request := func(path, body, proof, sessionEpoch string, includeCookies bool) (int, string, http.Header) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, cfg.DomainURL+path, strings.NewReader(body))
		req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
		req.Header.Set(fiber.HeaderAccept, fiber.MIMEApplicationJSON)
		req.Header.Set(fiber.HeaderOrigin, cfg.DomainURL)
		req.Header.Set("X-Goadmin-Session-Maintenance", "1")
		req.Header.Set("X-Goadmin-Session-Epoch", sessionEpoch)
		if proof != "" {
			req.Header.Set(csrfservice.HeaderName, proof)
		}
		if includeCookies {
			for _, cookie := range cookies {
				req.AddCookie(cookie)
			}
		}
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		payload, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		cookies = append(cookies, resp.Cookies()...)
		return resp.StatusCode, string(payload), resp.Header
	}
	const input = `{"query":"  Лампа  "}`
	status, _, _ := request(RecordSearchPath, input, csrfToken, epoch, false)
	require.Equal(t, http.StatusUnauthorized, status)
	status, _, _ = request(RecordSearchPath, input, csrfToken, "stale-document", true)
	require.Equal(t, http.StatusConflict, status)
	status, _, _ = request(RecordSearchPath, input, "", epoch, true)
	require.Equal(t, 419, status)
	require.Zero(t, usersCalls.Load()+adminsCalls.Load())

	status, body, header := request(RecordSearchPath, input, csrfToken, epoch, true)
	require.Equal(t, http.StatusOK, status, body)
	require.Equal(t, "no-store", header.Get(fiber.HeaderCacheControl))
	require.Contains(t, body, `"providerKey":"admins"`)
	require.EqualValues(t, 1, adminsCalls.Load())

	status, body, _ = request(rolePreviewPath, `{"roleId":2}`, csrfToken, epoch, true)
	require.Equal(t, http.StatusOK, status, body)
	status, body, _ = request(RecordSearchPath, input, csrfToken, epoch, true)
	require.Equal(t, http.StatusOK, status, body)
	require.JSONEq(t, `{"groups":[{"providerKey":"users","title":{"text":"users"},"status":"ok",
		"items":[{"key":"1","title":"users","href":"/users/1"}]}],"partial":false}`, body)
	require.EqualValues(t, 1, adminsCalls.Load())
	require.EqualValues(t, 2, usersCalls.Load())

	status, _, _ = request("/record-search-test/write", "{}", csrfToken, epoch, true)
	require.Equal(t, http.StatusForbidden, status)
	require.Contains(t, accessLogs.String(), RecordSearchPath)
	require.NotContains(t, accessLogs.String(), "Лампа")
}

func recordSearchLogin(t *testing.T, app *fiber.App, origin string) ([]*http.Cookie, string) {
	t.Helper()
	resp, err := app.Test(httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/login", nil))
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	cookies := resp.Cookies()
	for range 2 {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, origin+"/auth/session/maintain", nil)
		req.Header.Set(maintenanceHeader, "1")
		req.Header.Set(fiber.HeaderOrigin, origin)
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		resp, err = app.Test(req)
		require.NoError(t, err)
		var result sessionMaintenanceResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
		require.NoError(t, resp.Body.Close())
		cookies = append(cookies, resp.Cookies()...)
		if resp.StatusCode == http.StatusOK {
			require.NotNil(t, result.Maintenance)
			return cookies, result.Maintenance.SessionEpoch
		}
		require.Equal(t, http.StatusConflict, resp.StatusCode)
	}
	t.Fatal("session maintenance did not settle")
	return nil, ""
}

func TestRecordSearchQueryValidation(t *testing.T) {
	app := fiber.New()
	app.Post(RecordSearchPath, func(c fiber.Ctx) error {
		query, err := readRecordSearchQuery(c)
		if err != nil {
			return err
		}
		return c.SendString(query)
	})
	for _, tc := range []struct {
		name, input string
		status      int
	}{
		{"unicode trim", `{"query":"  🌳я  "}`, 200},
		{"one code point", `{"query":"🌳"}`, 400},
		{"invalid utf8", "{\"query\":\"a\xffb\"}", 400},
		{"nul", `{"query":"a\u0000b"}`, 400},
		{"unknown field", `{"query":"ab","actor":1}`, 400},
		{"trailing JSON", `{"query":"ab"}{}`, 400},
		{"excess code points", `{"query":"` + strings.Repeat("я", 129) + `"}`, 400},
		{"excess bytes", `{"query":"` + strings.Repeat(" ", 4096) + `ab"}`, 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, RecordSearchPath, strings.NewReader(tc.input))
			req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
			response, err := app.Test(req)
			require.NoError(t, err)
			defer response.Body.Close()
			require.Equal(t, tc.status, response.StatusCode)
			if tc.status == 200 {
				body, err := io.ReadAll(response.Body)
				require.NoError(t, err)
				require.Equal(t, "🌳я", string(body))
			}
		})
	}
}
