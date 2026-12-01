package mcp

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/assurrussa/goadmin/host"
)

const (
	catalogKey      = "mcp.catalog"
	catalogPath     = "/agent-connections"
	catalogTitle    = "Agent connections"
	catalogExport   = catalogPath + "/export"
	catalogRevoke   = catalogPath + "/revoke"
	catalogIssued   = catalogPath + "/access"
	catalogDiagnose = catalogIssued + "/diagnose"
)

// Catalog assembles explicitly registered capabilities for a single host runtime.
// Construct a fresh catalog for each assembly, including retries after a build error.
type Catalog struct {
	mu           sync.Mutex
	origin       *url.URL
	entries      map[string]*catalogEntry
	frozen       bool
	app          *host.App
	built        bool
	shift        *shiftStore
	remote       *remoteHandler
	issuedRefKey string
}

type catalogEntry struct {
	protected   bool
	remoteOnly  bool
	operation   OperationDescriptor
	owner       string
	title       string
	description string
	confirmed   bool
	permissions []string
	tools       []catalogTool
	handler     catalogAccess
	proxy       netip.Addr
}

type catalogTool struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Fields      []string `json:"fields,omitempty"`
}

// NewCatalog fixes the external origin used for pairing and configuration exports.
func NewCatalog(origin string) (*Catalog, error) {
	u, err := adminOrigin(origin)
	if err != nil {
		return nil, err
	}
	return &Catalog{origin: u, entries: make(map[string]*catalogEntry), issuedRefKey: rand.Text()}, nil
}

func (c *Catalog) registerRead(cfg Config, owner string, r Resource, operation *OperationDescriptor) error {
	if c == nil {
		return nil
	}
	entry := &catalogEntry{
		owner: owner, title: r.Consent.Title, description: r.Consent.Description,
		permissions: []string{r.Permission.String()}, proxy: cfg.TrustedProxy,
	}
	if entry.title == "" {
		entry.title = r.Name
	}
	if operation != nil {
		entry.operation, entry.protected = *operation, true
	} else {
		version, err := legacyReadVersion(r)
		if err != nil {
			return err
		}
		entry.operation = OperationDescriptor{
			ID: "read" + strings.ReplaceAll(r.Path, "/", "."), Group: r.Name, Version: version, Policy: PolicyRead,
		}
	}
	if entry.description == "" {
		entry.description = r.Description
	}
	add := func(name, description string, fields []Field) {
		keys := make([]string, 1, len(fields)+1)
		keys[0] = "id"
		for _, f := range fields {
			keys = append(keys, f.Key)
		}
		entry.tools = append(entry.tools, catalogTool{Name: name, Description: description, Fields: keys})
	}
	if r.Search != nil {
		add(r.Search.ToolName, r.Search.Description, r.Search.Fields)
	}
	if r.Detail != nil {
		add(r.Detail.ToolName, r.Detail.Description, r.Detail.Fields)
	}
	return c.register(cfg.Origin, r.Path, entry)
}

// Legacy resources have no host-supplied operation version. Compare their
// configured permissions and tool schemas when applying a saved template.
func legacyReadVersion(resource Resource) (string, error) {
	r := resource.snapshot()
	if r.Search != nil {
		r.Search.Description = ""
		if r.Search.Query != nil {
			normalizeReadParameter(r.Search.Query)
		}
		for i := range r.Search.Filters {
			normalizeReadParameter(&r.Search.Filters[i].Parameter)
		}
		slices.SortFunc(r.Search.Filters, func(a, b Filter) int { return cmp.Compare(a.Name, b.Name) })
		normalizeReadFields(r.Search.Fields)
	}
	if r.Detail != nil {
		r.Detail.Description = ""
		normalizeReadParameter(&r.Detail.ID)
		normalizeReadFields(r.Detail.Fields)
	}
	shape, err := json.Marshal(struct {
		Permission            string  `json:"permission"`
		AllowExternalSessions bool    `json:"allowExternalSessions"`
		Search                *Search `json:"search"`
		Detail                *Detail `json:"detail"`
	}{r.Permission.String(), r.AllowExternalSessions, r.Search, r.Detail})
	if err != nil {
		return "", fmt.Errorf("mcp: fingerprint legacy read operation: %w", err)
	}
	digest := sha256.Sum256(shape)
	return "legacy-" + base64.RawURLEncoding.EncodeToString(digest[:]), nil
}

func normalizeReadParameter(p *Parameter) {
	p.Description = ""
	slices.Sort(p.Enum)
}

func normalizeReadFields(fields []Field) {
	for i := range fields {
		fields[i].Description = ""
	}
	slices.SortFunc(fields, func(a, b Field) int { return cmp.Compare(a.Key, b.Key) })
}

func (c *Catalog) registerAction(cfg Config, owner string, a Action, delegated *DelegatedOperation) error {
	if cfg.CatalogOwnerModule != "" {
		return errors.New("mcp: CatalogOwnerModule is only valid for a CRUD adapter")
	}
	if c == nil {
		return nil
	}
	fields := make([]string, 0, len(a.ResultFields))
	for _, f := range a.ResultFields {
		fields = append(fields, f.Key)
	}
	permissions := make([]string, 0, len(a.Permissions))
	for _, permission := range a.Permissions {
		permissions = append(permissions, permission.String())
	}
	operation := OperationDescriptor{ID: a.Namespace + "." + a.Key, Group: a.Namespace, Version: a.Version, Policy: PolicyConfirmed}
	help := a.ConfirmLabel
	if delegated != nil {
		operation.Policy, operation.Group, operation.Scope = PolicyDelegated, delegated.Group, delegated.Scope
		help = a.Description
	}
	return c.register(cfg.Origin, a.Path, &catalogEntry{
		operation: operation, protected: delegated != nil, remoteOnly: delegated != nil && delegated.RemoteOnly, owner: owner,
		title: a.Title, description: a.Description, confirmed: delegated == nil,
		permissions: permissions, proxy: cfg.TrustedProxy,
		tools: []catalogTool{{Name: a.ProposeTool, Description: help}, {Name: a.StatusTool, Fields: fields}},
	})
}

func (c *Catalog) register(origin, path string, entry *catalogEntry) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.origin == nil || c.origin.String() != origin {
		return errors.New("mcp: capability must use the catalog origin")
	}
	if c.frozen || c.app != nil {
		return errors.New("mcp: catalog registration is closed")
	}
	if _, exists := c.entries[path]; exists {
		return fmt.Errorf("mcp: duplicate catalog path %q", path)
	}
	for _, existing := range c.entries {
		for _, tool := range entry.tools {
			if slices.ContainsFunc(existing.tools, func(t catalogTool) bool { return t.Name == tool.Name }) {
				return fmt.Errorf("mcp: duplicate catalog tool %q", tool.Name)
			}
		}
		if entry.operation.ID != "" && existing.operation.ID == entry.operation.ID {
			return fmt.Errorf("mcp: duplicate catalog operation %q", entry.operation.ID)
		}
	}
	c.entries[path] = entry
	return nil
}

func (c *Catalog) bind(app *host.App, path, owner string, h catalogAccess) error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry := c.entries[path]
	if entry == nil || entry.owner != owner || entry.handler != nil {
		return fmt.Errorf("mcp: unexpected or duplicate binding for %q", path)
	}
	if app.Unwrap() == nil || (c.app != nil && app.Unwrap() != c.app.Unwrap()) {
		return errors.New("mcp: catalog cannot span host runtimes")
	}
	c.app, entry.handler = app, h
	return nil
}

// The Remote feature depends on the catalog, so it binds after the catalog's
// own extension is built but before either route can serve requests.
func (c *Catalog) bindRemote(app *host.App, remote *remoteHandler) error {
	if c == nil || app == nil || remote == nil {
		return errors.New("mcp: remote connections require a catalog runtime")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.built || c.app == nil || c.app.Unwrap() != app.Unwrap() || c.remote != nil {
		return errors.New("mcp: unexpected or duplicate remote catalog binding")
	}
	c.remote = remote
	return nil
}

func (c *Catalog) isProtected(path string) bool {
	return c != nil && c.entries[path] != nil && c.entries[path].protected
}

// A paths-only consent from an older browser cannot grant delegated writes.
func (c *Catalog) acceptsDelegatedConsent(paths, selected []string) bool {
	var required []string
	for _, path := range paths {
		if entry := c.entries[path]; entry != nil && entry.operation.Policy == PolicyDelegated {
			required = append(required, entry.operation.ID)
		}
	}
	slices.Sort(required)
	return slices.Equal(required, slices.Sorted(slices.Values(selected)))
}

// Module freezes registrations and mounts the operator's connection catalog.
// The host builds every declared owner before mounting the catalog.
func (c *Catalog) Module() (host.Module, error) {
	if c == nil {
		return host.Module{}, errors.New("mcp: catalog required")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.origin == nil || c.frozen || c.app != nil {
		return host.Module{}, errors.New("mcp: catalog must be initialized and frozen once")
	}
	if _, ok := c.shiftProxy(); !ok {
		for _, entry := range c.entries {
			if entry.protected && !entry.remoteOnly {
				return host.Module{}, errors.New("mcp: protected operations require a common trusted proxy policy for shift consent")
			}
		}
	}
	c.frozen = true
	owners := make([]string, 0, len(c.entries))
	for _, e := range c.entries {
		owners = append(owners, e.owner)
	}
	slices.Sort(owners)
	routes := []string{
		"GET " + catalogPath, "GET " + catalogIssued, "POST " + catalogDiagnose, "POST " + catalogExport, "POST " + catalogRevoke,
	}
	routes = append(routes, "GET "+catalogTemplates, "POST "+catalogTemplates)
	if _, ok := c.shiftProxy(); ok {
		routes = append(routes, shiftRoutes()...)
	}
	return host.DefinedFeatureModule(host.ModuleDescriptor{
		Key: catalogKey, Requires: slices.Compact(owners), Routes: routes,
	}, catalogFeature{catalog: c}), nil
}

// A common device endpoint must use one trusted socket-peer policy.
// Heterogeneous entries retain their individual routes.
func (c *Catalog) shiftProxy() (netip.Addr, bool) {
	var proxy netip.Addr
	first := true
	for _, entry := range c.entries {
		if entry.remoteOnly {
			continue
		}
		if first {
			proxy, first = entry.proxy, false
		} else if proxy != entry.proxy {
			return netip.Addr{}, false
		}
	}
	return proxy, !first
}

func (c *Catalog) describe(d description) description {
	if c != nil && c.shift != nil {
		d.ShiftVersion = shiftVersion
	}
	return d
}

type catalogFeature struct{ catalog *Catalog }

func (f catalogFeature) Descriptor() host.FeatureDescriptor {
	items := []host.Item{
		{Name: catalogTitle, Href: catalogPath, Icon: "link"},
		{Name: "Issued MCP access", Href: catalogIssued, Icon: "sessions"},
	}
	if _, ok := f.catalog.shiftProxy(); ok {
		items = append(items, host.Item{Name: "Shift connection", Href: shiftConsentPath, Icon: "sessions"})
	}
	return host.FeatureDescriptor{Key: catalogKey, Menu: host.Menu{Sections: []host.Section{{
		Key: "system", Items: items,
	}}}}
}

func (f catalogFeature) Build(host.Menu) host.ExtensionBuilder {
	return func(app *host.App) (*host.Extension, error) {
		c := f.catalog
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.built || app.Unwrap() == nil || (c.app != nil && c.app.Unwrap() != app.Unwrap()) {
			return nil, errors.New("mcp: catalog requires a single host runtime")
		}
		for path, entry := range c.entries {
			if entry.handler == nil {
				return nil, fmt.Errorf("mcp: catalog owner %q did not bind %q", entry.owner, path)
			}
		}
		c.app, c.built = app, true
		h := catalogHandler{app: app, catalog: c}
		ext := host.NewExtension().WithRegister(h.register)
		if proxy, ok := c.shiftProxy(); ok {
			c.shift = newShiftStore(c.origin.String())
			shift := shiftHandler{catalogHandler: h, device: resourceHandler{originHost: c.origin.Host, trustedProxy: proxy}}
			ext.WithMiddlewares(shift.nativeLogout).WithPublicRegister(shift.registerDevice).WithRegister(shift.registerBrowser)
		}
		return ext, nil
	}
}
