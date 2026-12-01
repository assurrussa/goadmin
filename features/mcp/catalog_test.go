package mcp //nolint:testpackage // Verify assembly rejects absent or cross-runtime bindings.

import (
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/assurrussa/goadmin/host"
	"github.com/assurrussa/goadmin/hosttest"
)

const testReadingsOwner = "crud.readings"

func TestCatalogRegistrationAndRuntimeBinding(t *testing.T) {
	const origin = "https://admin.example.test"
	_, err := NewCatalog(origin + "/other")
	require.Error(t, err)
	c, err := NewCatalog(origin + "/")
	require.NoError(t, err)
	cfg := Config{Origin: origin, Catalog: c}
	resource := testResource()
	_, err = Adapter(cfg, resource)
	require.Error(t, err)
	cfg.CatalogOwnerModule = testReadingsOwner
	otherOrigin := cfg
	otherOrigin.Origin = "https://other.example.test"
	_, err = Adapter(otherOrigin, resource)
	require.Error(t, err)
	adapter, err := Adapter(cfg, resource)
	require.NoError(t, err)
	require.Equal(t, cfg.CatalogOwnerModule, adapter.ExpectedOwnerModule)
	_, err = Adapter(cfg, resource)
	require.ErrorContains(t, err, "duplicate catalog path")
	other := resource
	other.Path = "/agent/other"
	_, err = Adapter(cfg, other)
	require.ErrorContains(t, err, "duplicate catalog tool")
	resource.Search.Fields[0].Key = "changed"
	require.NotContains(t, c.entries[adapter.BasePath].tools[0].Fields, "changed")
	mod, err := c.Module()
	require.NoError(t, err)
	require.Equal(t, []string{cfg.CatalogOwnerModule}, mod.Descriptor().Requires)
	_, err = c.Module()
	require.Error(t, err)
	_, err = Adapter(cfg, resource)
	require.Error(t, err)

	base := hosttest.NewApp(t).App
	second := hosttest.NewApp(t).App
	build := catalogFeature{catalog: c}.Build(host.Menu{})
	_, err = build(host.WrapApp(base))
	require.ErrorContains(t, err, "did not bind")
	_, err = adapter.Build(host.WrapApp(base), nil)
	require.NoError(t, err)
	_, err = build(host.WrapApp(second))
	require.ErrorContains(t, err, "single host runtime")
	_, err = build(host.WrapApp(base))
	require.NoError(t, err)
	_, err = build(host.WrapApp(base))
	require.Error(t, err)
	_, err = adapter.Build(host.WrapApp(second), nil)
	require.Error(t, err)
}

func TestMCPAccessMenuTracksEnabledFeatures(t *testing.T) {
	const setupLink = "/agent-connections#remote-mcp"
	catalog, err := NewCatalog("https://admin.example.test")
	require.NoError(t, err)

	items := func(features ...host.Feature) []host.Item {
		t.Helper()
		navigation := host.NewRegistry(features...).Menu()
		require.Len(t, navigation.Sections, 1)
		require.Equal(t, "system", navigation.Sections[0].Key)
		return navigation.Sections[0].Items
	}

	catalogMenu := host.Item{Name: catalogTitle, Href: catalogPath, Icon: "link"}
	issuedMenu := host.Item{Name: "Issued MCP access", Href: catalogIssued, Icon: "sessions"}
	shiftMenu := host.Item{Name: "Shift connection", Href: shiftConsentPath, Icon: "sessions"}
	remoteMenu := host.Item{Name: "Remote MCP setup", Href: setupLink, Icon: "access"}
	feature := catalogFeature{catalog: catalog}

	require.Equal(t, []host.Item{catalogMenu, issuedMenu}, items(feature))
	catalog.entries["/agent/remote-only"] = &catalogEntry{remoteOnly: true}
	require.Equal(t, []host.Item{catalogMenu, issuedMenu, remoteMenu}, items(feature, remoteFeature{}))
	catalog.entries["/agent/reading"] = &catalogEntry{}
	require.Equal(t, []host.Item{catalogMenu, issuedMenu, shiftMenu}, items(feature))
	require.Equal(t, []host.Item{catalogMenu, issuedMenu, shiftMenu, remoteMenu}, items(feature, remoteFeature{}))

	module, err := catalog.Module()
	require.NoError(t, err)
	require.Contains(t, module.Descriptor().Routes, "GET "+shiftConsentPath)
	require.Contains(t, module.Descriptor().Routes, "GET "+catalogIssued)
}

func TestCatalogListsActualGrantDeadlines(t *testing.T) {
	now := time.Now()
	read := newGrantStore()
	action := newActionPairings()
	read.now = func() time.Time { return now }
	action.now = read.now
	actor := host.Actor{AdminID: 1, SubjectID: "subject"}
	ip := netip.MustParseAddr("192.0.2.3")
	code, secret, ok := read.start(ip)
	require.True(t, ok)
	require.True(t, read.decide(code, true, actor, host.ReadSessionBinding{}))
	readDetails := []catalogConnection{{ID: code, Kind: "read", ExpiresAt: now.Add(grantLifetime)}}
	require.Equal(t, readDetails, read.connectionDetails(actor))
	_, _, status := read.exchange(secret)
	require.Equal(t, http.StatusOK, status)

	code, secret, ok = action.start(ip)
	require.True(t, ok)
	// This browser lease ends before the general 15-minute grant limit.
	deadline := now.Add(time.Minute)
	require.True(t, action.approve(code, actionGrant{actor: actor, browser: "original-login", deadline: deadline}))
	beforeExchange := action.connectionDetails("original-login")
	require.Len(t, beforeExchange, 1)
	grant, _, _, status := action.exchange(secret)
	require.Equal(t, http.StatusOK, status)
	expected := []catalogConnection{{ID: grant.id, Kind: "confirmed", ExpiresAt: deadline}}
	require.Equal(t, expected, beforeExchange)
	require.Empty(t, action.connectionDetails("other-login"))
	now = now.Add(30 * time.Second)
	require.Equal(t, expected, action.connectionDetails("original-login"))
	require.Equal(t, readDetails, read.connectionDetails(actor))
	now = deadline
	require.Empty(t, action.connectionDetails("original-login"))
}

// The native binding fails for this login. Only opted-in read resources may
// use the verified external binding, and they still need their own permission.
func TestCatalogExternalLoginPolicy(t *testing.T) {
	fixture := hosttest.NewApp(t)
	r := testResource()
	actor := host.Actor{AdminID: 7, SubjectID: "external"}
	fixture.MockRoleService.EXPECT().AdminCan(gomock.Any(), actor.AdminID, r.Permission.Domain, r.Permission.Action).Return(true)
	reader := &resourceHandler{app: host.WrapApp(fixture.App), resource: r}
	app := fiber.New()
	c := app.AcquireCtx(&fasthttp.RequestCtx{})
	defer app.ReleaseCtx(c)
	s := &catalogSession{ctx: c, actor: actor, logins: map[bool]catalogLogin{
		false: {err: host.ErrReadSessionEnded}, true: {},
	}}
	allowed, err := reader.available(s)
	require.False(t, allowed)
	require.ErrorIs(t, err, host.ErrReadSessionEnded)
	reader.resource.AllowExternalSessions = true
	allowed, err = reader.available(s)
	require.NoError(t, err)
	require.True(t, allowed)
	action := &actionHandler{}
	allowed, err = action.available(s)
	require.False(t, allowed)
	require.ErrorIs(t, err, host.ErrReadSessionEnded)
	ids, err := action.connections(s)
	require.Empty(t, ids)
	require.ErrorIs(t, err, host.ErrReadSessionEnded)
}
