package mcp

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/assurrussa/goadmin/host"
	integrationroles "github.com/assurrussa/goadmin/internal/auth"
)

// A page or export can cover many resources. Verify each supported login type
// once per request; each resource still checks its own current permissions.
type catalogSession struct {
	ctx    fiber.Ctx
	app    *host.App
	actor  host.Actor
	logins map[bool]catalogLogin
}

type catalogLogin struct {
	binding host.ReadSessionBinding
	err     error
}

func (s *catalogSession) login(external bool) catalogLogin {
	if login, ok := s.logins[external]; ok {
		return login
	}
	var login catalogLogin
	if external {
		login.binding, login.err = s.app.BindDelegatedReadWithExternal(s.ctx)
	} else {
		login.binding, login.err = s.app.BindDelegatedRead(s.ctx)
	}
	s.logins[external] = login
	return login
}

func catalogDenied(err error) bool {
	return errors.Is(err, host.ErrReadSessionEnded) || errors.Is(err, host.ErrReadSessionDenied) ||
		errors.Is(err, host.ErrExternalRecoveryRequired)
}

type catalogAccess interface {
	available(session *catalogSession) (bool, error)
	connections(session *catalogSession) ([]catalogConnection, error)
	revokeOwn(session *catalogSession, id string) (bool, error)
	shiftBinding(session *catalogSession) catalogLogin
	shiftAvailable(session *catalogSession) (bool, error)
	renewShift(ctx context.Context, authorization shiftRenewal) error
}

func (h *resourceHandler) available(s *catalogSession) (bool, error) {
	if err := s.login(h.resource.AllowExternalSessions).err; err != nil {
		return false, err
	}
	return h.canRead(s.ctx.Context(), s.actor), nil
}

func (h *resourceHandler) connections(s *catalogSession) ([]catalogConnection, error) {
	connections := h.grants.connectionDetails(s.actor)
	if h.catalog != nil && h.catalog.shift != nil {
		if owner, ok := s.shiftOwner(); ok {
			connections = append(connections, h.catalog.shift.connections(h.resource.Path, owner)...)
		}
	}
	return sortedConnections(connections), nil
}

func (h *resourceHandler) revokeOwn(s *catalogSession, id string) (bool, error) {
	if h.grants.revoke(id, s.actor) {
		return true, nil
	}
	if h.catalog != nil && h.catalog.shift != nil {
		if owner, ok := s.shiftOwner(); ok {
			return h.catalog.shift.revokeRead(h.resource.Path, id, owner), nil
		}
	}
	return false, nil
}

func (h *actionHandler) available(s *catalogSession) (bool, error) {
	login := s.login(false)
	if login.err != nil {
		return false, login.err
	}
	err := h.checkSession(s.ctx.Context(), login.binding)
	return err == nil, err
}

func (h *actionHandler) catalogBrowserID(s *catalogSession) (string, error) {
	if err := s.login(false).err; err != nil {
		return "", err
	}
	cookie := s.ctx.Cookies(h.sessionName)
	if cookie == "" {
		return "", host.ErrReadSessionEnded
	}
	return host.CSRFSessionBinding(cookie), nil
}

func (h *actionHandler) connections(s *catalogSession) ([]catalogConnection, error) {
	id, err := h.catalogBrowserID(s)
	if err != nil {
		return nil, err
	}
	connections := h.grants.connectionDetails(id)
	if h.catalog != nil && h.catalog.shift != nil {
		connections = append(connections, h.catalog.shift.connections(h.action.Path, shiftOwner{actor: s.actor, browser: id})...)
	}
	return sortedConnections(connections), nil
}

func (h *actionHandler) revokeOwn(s *catalogSession, connection string) (bool, error) {
	id, err := h.catalogBrowserID(s)
	if err != nil {
		return false, err
	}
	return h.revokeConnection(s.ctx.Context(), id, connection)
}

type catalogHandler struct {
	app     *host.App
	catalog *Catalog
}

func (h catalogHandler) register(app *fiber.App) {
	app.Get(catalogPath, h.page)
	app.Post(catalogExport, h.sameOrigin, h.exportConfig)
	app.Post(catalogRevoke, h.sameOrigin, h.revoke)
	app.Get(catalogTemplates, h.templates)
	app.Get(catalogIssued, h.issued)
	app.Post(catalogDiagnose, h.sameOrigin, h.diagnose)
	app.Post(catalogTemplates, h.sameOrigin, h.templates)
}

func (h catalogHandler) sameOrigin(c fiber.Ctx) error {
	return requireBrowserOrigin(c, h.catalog.origin)
}

func (h catalogHandler) session(c fiber.Ctx) (*catalogSession, error) {
	c.Set("Cache-Control", "no-store")
	c.Set("Referrer-Policy", "same-origin")
	actor, ok := h.app.CurrentActor(c)
	if !ok {
		return nil, fiber.ErrUnauthorized
	}
	c.SetContext(integrationroles.WithCanonicalAuthorization(c.Context()))
	return &catalogSession{ctx: c, app: h.app, actor: actor, logins: make(map[bool]catalogLogin)}, nil
}

// Only browser-visible connection metadata crosses the grant store boundary.
type catalogConnection struct {
	ID          string             `json:"id"`
	Kind        string             `json:"kind"`
	ExpiresAt   time.Time          `json:"expiresAt"`
	Shift       bool               `json:"shift,omitempty"`
	ClientID    string             `json:"clientId,omitempty"`
	Operations  []catalogGrantedOp `json:"operations,omitempty"`
	Unavailable int                `json:"unavailable,omitempty"`
}

type catalogGrantedOp struct {
	ID     string          `json:"id"`
	Title  string          `json:"title"`
	Policy OperationPolicy `json:"policy"`
}

func sortedConnections(connections []catalogConnection) []catalogConnection {
	slices.SortFunc(connections, func(a, b catalogConnection) int { return strings.Compare(a.ID, b.ID) })
	return connections
}

func connectionIDs(connections []catalogConnection) []string {
	ids := make([]string, 0, len(connections))
	for _, conn := range connections {
		ids = append(ids, conn.ID)
	}
	return ids
}

type catalogCard struct {
	*OperationDescriptor
	Path        string              `json:"path,omitempty"`
	Title       string              `json:"title,omitempty"`
	Description string              `json:"description,omitempty"`
	Available   bool                `json:"available"`
	Confirmed   bool                `json:"confirmed,omitempty"`
	Remote      bool                `json:"remote,omitempty"`
	Permissions []string            `json:"permissions,omitempty"`
	Tools       []catalogTool       `json:"tools,omitempty"`
	Connections []catalogConnection `json:"connections"`
}

func (h catalogHandler) page(c fiber.Ctx) error {
	return h.renderCatalog(c, false)
}

func (h catalogHandler) issued(c fiber.Ctx) error {
	return h.renderCatalog(c, true)
}

func (h catalogHandler) renderCatalog(c fiber.Ctx, activeOnly bool) error {
	session, err := h.session(c)
	if err != nil {
		return err
	}
	cards, err := h.nativeCatalogCards(session, activeOnly)
	if err != nil && !activeOnly {
		return agentJSON(c, http.StatusServiceUnavailable, problemUnavailable)
	}
	checkUnavailable := err != nil
	props := map[string]any{"shiftAvailable": h.catalog.shift != nil}
	remoteCard, err := h.remoteCatalogCard(session, activeOnly)
	if err != nil && !activeOnly {
		return agentJSON(c, http.StatusServiceUnavailable, problemUnavailable)
	}
	checkUnavailable = checkUnavailable || err != nil
	if len(remoteCard.Connections) > 0 {
		cards = append(cards, remoteCard)
	}
	if activeOnly {
		diagnosis := h.diagnosticOptions(session)
		diagnosis.Unavailable = diagnosis.Unavailable || checkUnavailable
		return h.app.Render(c, "agent/IssuedAccess", map[string]any{
			"resources": cards, "diagnosis": diagnosis,
		})
	}
	if h.catalog.remote != nil {
		props["remoteURL"] = h.catalog.remote.resource
	}
	props["resources"] = cards
	return h.app.Render(c, "agent/ConnectionCatalog", props)
}

func (h catalogHandler) remoteCatalogCard(s *catalogSession, activeOnly bool) (catalogCard, error) {
	remote := h.catalog.remote
	if remote == nil {
		return catalogCard{}, nil
	}
	list := remote.catalogConnections
	if activeOnly {
		list = remote.issuedConnections
	}
	connections, err := list(s.ctx.Context(), s.actor)
	if errors.Is(err, errRemoteGrantUnavailable) {
		return catalogCard{}, nil
	}
	if err != nil || len(connections) == 0 {
		return catalogCard{}, err
	}
	return catalogCard{Path: remoteResourcePath, Title: "Remote MCP", Remote: true, Connections: connections}, nil
}

func (h catalogHandler) nativeCatalogCards(session *catalogSession, activeOnly bool) ([]catalogCard, error) {
	cards := []catalogCard{}
	var checkErr error
	for _, path := range slices.Sorted(maps.Keys(h.catalog.entries)) {
		entry := h.catalog.entries[path]
		if entry.remoteOnly {
			continue
		}
		connections, listErr := entry.handler.connections(session)
		if listErr != nil && !catalogDenied(listErr) {
			if !activeOnly {
				return nil, listErr
			}
			checkErr = listErr
			continue
		}
		if activeOnly && len(connections) == 0 {
			continue
		}
		allowed, authErr := entry.handler.available(session)
		if authErr != nil && !catalogDenied(authErr) {
			if !activeOnly {
				return nil, authErr
			}
			checkErr = authErr
		}
		if !allowed && len(connections) == 0 {
			continue
		}
		card := catalogCard{Path: path, Connections: connections, Available: allowed}
		if allowed {
			card.OperationDescriptor = &entry.operation
			card.Title, card.Description, card.Confirmed, card.Tools = entry.title, entry.description, entry.confirmed, entry.tools
			card.Permissions = entry.permissions
		} else if activeOnly {
			card.Path = ""
			card.Connections = slices.Clone(card.Connections)
			for i, connection := range card.Connections {
				card.Connections[i] = catalogConnection{
					ID: h.issuedRef(session.actor, path, connection.ID), ExpiresAt: connection.ExpiresAt,
					Shift: connection.Shift, Unavailable: 1,
				}
			}
		}
		cards = append(cards, card)
	}
	return cards, checkErr
}

func (h catalogHandler) exportConfig(c fiber.Ctx) error {
	session, err := h.session(c)
	if err != nil {
		return err
	}
	var input struct {
		Paths []string `json:"paths"`
	}
	const maxSelectedPaths = 32
	if !readJSONObject(c, &input, maxSelectedPaths*maxRequestSize) || len(input.Paths) == 0 || len(input.Paths) > maxSelectedPaths {
		return agentJSON(c, 422, "invalid_request")
	}
	seen := make(map[string]bool, len(input.Paths))
	for _, path := range input.Paths {
		if seen[path] {
			return agentJSON(c, 422, "invalid_request")
		}
		seen[path] = true
		e := h.catalog.entries[path]
		if e == nil || e.remoteOnly {
			return agentJSON(c, 403, problemDenied)
		}
		allowed, authErr := e.handler.available(session)
		if authErr != nil && !catalogDenied(authErr) {
			return agentJSON(c, 503, problemUnavailable)
		}
		if !allowed {
			return agentJSON(c, 403, problemDenied)
		}
	}
	return c.JSON(fiber.Map{"version": 1, "admin_url": h.catalog.origin.String(), "resource_paths": input.Paths})
}

func (h catalogHandler) revoke(c fiber.Ctx) error {
	session, err := h.session(c)
	if err != nil {
		return err
	}
	var input struct {
		Path         string `json:"path"`
		ConnectionID string `json:"connectionId"`
	}
	if !readAgentJSON(c, &input) || input.ConnectionID == "" {
		return agentJSON(c, 422, "invalid_request")
	}
	var found bool
	if h.catalog.remote != nil && input.Path == remoteResourcePath {
		err = h.catalog.remote.revokeCatalogConnection(c.Context(), session.actor, input.ConnectionID)
		if errors.Is(err, errRemoteGrantUnavailable) {
			return agentJSON(c, 404, problemNotFound)
		}
		found = err == nil
	} else {
		found, err = h.revokeOwnNative(session, input.Path, input.ConnectionID)
	}
	if err != nil && !catalogDenied(err) {
		return agentJSON(c, 503, problemUnavailable)
	}
	if !found || err != nil {
		return agentJSON(c, 404, problemNotFound)
	}
	return c.SendStatus(http.StatusNoContent)
}

func (h catalogHandler) revokeOwnNative(s *catalogSession, path, id string) (bool, error) {
	if path == "" {
		var err error
		path, id, err = h.ownIssuedRef(s, id)
		if err != nil {
			return false, err
		}
	}
	entry := h.catalog.entries[path]
	if entry == nil {
		return false, nil
	}
	return entry.handler.revokeOwn(s, id)
}
