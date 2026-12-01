package mcp

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/ory/fosite"
	"github.com/ory/fosite/compose"
	"github.com/ory/fosite/handler/oauth2"

	"github.com/assurrussa/goadmin/features/mcp/internal/remoteoauth"
	"github.com/assurrussa/goadmin/host"
)

const (
	remoteModuleKey       = "mcp.remote"
	remoteResourcePath    = "/mcp"
	remoteIssuerPath      = "/mcp/oauth"
	remoteMetadataPath    = "/.well-known/oauth-protected-resource/mcp"
	remoteIssuerMetadata  = "/.well-known/oauth-authorization-server/mcp/oauth"
	remoteAuthorizePath   = remoteIssuerPath + "/authorize"
	remoteTokenPath       = remoteIssuerPath + "/token"
	remoteRevocationPath  = remoteIssuerPath + "/revoke"
	remoteRegistration    = remoteIssuerPath + "/register"
	remoteScopeRead       = "read"
	remoteScopeWrite      = "write"
	remoteScopeOffline    = "offline_access"
	remoteAccessLifetime  = 5 * time.Minute
	remoteCodeLifetime    = 3 * time.Minute
	remoteConsentLifetime = 8 * time.Hour
	remoteCodeGrant       = "authorization_code"
	remoteRefreshGrant    = "refresh_token"
	remoteClientAuthNone  = "none"
)

var (
	remoteScopes    = []string{remoteScopeRead, remoteScopeWrite, remoteScopeOffline}
	remoteGrants    = []string{remoteCodeGrant, remoteRefreshGrant}
	chatGPTCallback = regexp.MustCompile(`^https://chatgpt\.com/` +
		`(connector_platform_oauth_redirect|connector/oauth/[A-Za-z0-9_-]{1,160})$`)
	remoteClientID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// RemoteClient declares a pre-registered public OAuth client. Callbacks are
// exact. Register a loopback callback for Codex with its actual port and path.
type RemoteClient struct {
	ID          string
	RedirectURI string
}

// RemoteConfig opts the host into a separate OAuth issuer and HTTPS Streamable
// HTTP. The issuer key is dedicated to this deployment and survives restarts.
type RemoteConfig struct {
	Catalog                  *Catalog
	HMACKey                  []byte
	Clients                  []RemoteClient
	AllowChatGPTRegistration bool
}

// RemoteModule builds the optional Remote MCP feature. The catalog remains the
// authority for all tool schemas, policies and permission checks.
func RemoteModule(cfg RemoteConfig) (host.Module, error) {
	if cfg.Catalog == nil || cfg.Catalog.origin == nil || cfg.Catalog.origin.Scheme != schemeHTTPS {
		return host.Module{}, errors.New("mcp: Remote requires a catalog with a public HTTPS origin")
	}
	if len(cfg.HMACKey) < 32 || (len(cfg.Clients) == 0 && !cfg.AllowChatGPTRegistration) {
		return host.Module{}, errors.New("mcp: Remote requires a dedicated issuer key and at least one client registration mode")
	}
	seen := make(map[string]bool, len(cfg.Clients))
	for _, client := range cfg.Clients {
		if !remoteClientID.MatchString(client.ID) || !validRemoteCallback(client.RedirectURI) || seen[client.ID] {
			return host.Module{}, errors.New("mcp: invalid or duplicate pre-registered Remote OAuth client")
		}
		seen[client.ID] = true
	}
	cfg.HMACKey = slices.Clone(cfg.HMACKey)
	cfg.Clients = slices.Clone(cfg.Clients)
	routes := []string{
		"GET " + remoteMetadataPath, "GET " + remoteIssuerMetadata,
		"GET " + remoteResourcePath, "POST " + remoteResourcePath, "DELETE " + remoteResourcePath,
		"GET " + remoteAuthorizePath, "POST " + remoteAuthorizePath,
		"POST " + remoteTokenPath, "POST " + remoteRevocationPath,
	}
	if cfg.AllowChatGPTRegistration {
		routes = append(routes, "POST "+remoteRegistration)
	}
	return host.DefinedFeatureModule(host.ModuleDescriptor{
		Key: remoteModuleKey, Requires: []string{catalogKey}, Routes: routes,
	}, remoteFeature{cfg: cfg}), nil
}

func validRemoteCallback(raw string) bool {
	if len(raw) > 2048 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Host == "" || u.User != nil || u.Opaque != "" || strings.Contains(raw, "#") {
		return false
	}
	if u.Scheme == schemeHTTPS {
		return true
	}
	if u.Scheme != schemeHTTP || u.Port() == "" || u.Path == "" {
		return false
	}
	return u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
}

type remoteFeature struct{ cfg RemoteConfig }

func (remoteFeature) Descriptor() host.FeatureDescriptor {
	return host.FeatureDescriptor{Key: remoteModuleKey, Menu: host.Menu{Sections: []host.Section{{
		Key: "system", Items: []host.Item{{Name: "Remote MCP setup", Href: catalogPath + "#remote-mcp", Icon: "access"}},
	}}}}
}

func (f remoteFeature) Build(host.Menu) host.ExtensionBuilder {
	return func(app *host.App) (*host.Extension, error) {
		origin := f.cfg.Catalog.origin.String()
		issuer, resource := origin+remoteIssuerPath, origin+remoteResourcePath
		clients := make([]*fosite.DefaultClient, 0, len(f.cfg.Clients))
		for _, client := range f.cfg.Clients {
			clients = append(clients, remotePublicClient(resource, client.ID, client.RedirectURI))
		}
		store, err := remoteoauth.NewStore(app.TxManager(), issuer, resource, clients...)
		if err != nil {
			return nil, err
		}
		cfg := &fosite.Config{
			GlobalSecret: f.cfg.HMACKey, EnforcePKCE: true, EnforcePKCEForPublicClients: true,
			AccessTokenLifespan: remoteAccessLifetime, RefreshTokenLifespan: remoteConsentLifetime,
			AuthorizeCodeLifespan: remoteCodeLifetime, RefreshTokenScopes: []string{remoteScopeOffline},
		}
		strategy := compose.NewOAuth2HMACStrategy(cfg)
		provider := compose.Compose(cfg, store, strategy,
			compose.OAuth2AuthorizeExplicitFactory, compose.OAuth2RefreshTokenGrantFactory,
			compose.OAuth2PKCEFactory, compose.OAuth2TokenRevocationFactory, compose.OAuth2TokenIntrospectionFactory,
		)
		h := &remoteHandler{
			app: app, catalog: f.cfg.Catalog, origin: origin, issuer: issuer, resource: resource,
			provider: provider, store: store, strategy: strategy,
			grants: remoteGrantStore{tx: app.TxManager()},
			dcr:    f.cfg.AllowChatGPTRegistration,
		}
		if err := f.cfg.Catalog.bindRemote(app, h); err != nil {
			return nil, err
		}
		return host.NewExtension().WithPublicRegister(h.mountPublic).WithRegister(h.mountBrowser), nil
	}
}

type remoteHandler struct {
	app                      *host.App
	catalog                  *Catalog
	origin, issuer, resource string
	provider                 fosite.OAuth2Provider
	store                    *remoteoauth.Store
	strategy                 oauth2.CoreStrategy
	grants                   remoteGrantStore
	dcr                      bool
}

func (h *remoteHandler) mountPublic(app *fiber.App) {
	app.Get(remoteMetadataPath, h.requireAuthority, h.resourceMetadata)
	app.Get(remoteIssuerMetadata, h.requireAuthority, h.issuerMetadata)
	app.Post(remoteTokenPath, h.requireAuthority, h.token)
	app.Post(remoteRevocationPath, h.requireAuthority, h.revokeToken)
	if h.dcr {
		app.Post(remoteRegistration, h.requireAuthority, h.registerClient)
	}
	app.Post(remoteResourcePath, h.requireAuthority, h.serveMCP)
	app.Get(remoteResourcePath, h.requireAuthority, h.serveMCP)
	app.Delete(remoteResourcePath, h.requireAuthority, h.serveMCP)
}

func (h *remoteHandler) mountBrowser(app *fiber.App) {
	app.Get(remoteAuthorizePath, h.requireAuthority, h.authorize)
	app.Post(remoteAuthorizePath, h.requireAuthority, func(c fiber.Ctx) error {
		return requireBrowserOrigin(c, h.catalog.origin)
	}, h.authorize)
}

func (h *remoteHandler) requireAuthority(c fiber.Ctx) error {
	if !strings.EqualFold(string(c.Request().Header.Host()), h.catalog.origin.Host) {
		return c.SendStatus(http.StatusMisdirectedRequest)
	}
	return c.Next()
}

func remotePublicClient(resource, id, redirect string) *fosite.DefaultClient {
	return &fosite.DefaultClient{
		ID: id, Public: true, RedirectURIs: []string{redirect}, GrantTypes: remoteGrants,
		ResponseTypes: []string{fieldCode}, Scopes: remoteScopes, Audience: []string{resource},
	}
}
