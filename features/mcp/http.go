package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/netip"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/host"
	integrationroles "github.com/assurrussa/goadmin/internal/auth"
)

const (
	propTitle             = "title"
	fieldRequestID        = "request_id"
	fieldStatus           = "status"
	fieldReviewURL        = "review_url"
	fieldExpiresAt        = "expires_at"
	fieldError            = "error"
	fieldCode             = "code"
	fieldVerificationURL  = "verification_url"
	fieldDeviceSecret     = "device_secret"
	fieldExpiresIn        = "expires_in"
	decisionApprove       = "approve"
	propGrants            = "grants"
	propDescription       = "description"
	propConnectPath       = "connectPath"
	problemExpired        = "authorization_expired"
	problemDenied         = "denied"
	problemNotFound       = "not_found"
	problemInvalidInput   = "invalid_input"
	problemUnavailable    = "unavailable"
	problemOutcomeUnknown = "outcome_unknown"
)

var errInvalidReadResult = errors.New("mcp: invalid resource read result")

type resourceHandler struct {
	app          *host.App
	resource     Resource
	reader       Reader
	resolveRead  func(context.Context, host.ReadSessionBinding) (context.Context, host.Actor, error)
	grants       *grantStore
	origin       string
	originHost   string
	trustedProxy netip.Addr
	catalog      *Catalog
}

func newHandler(app *host.App, cfg Config, resource Resource, reader Reader) *resourceHandler {
	origin, _ := adminOrigin(cfg.Origin)
	return &resourceHandler{
		app: app, resource: resource, reader: reader, resolveRead: app.ResolveDelegatedRead, grants: newGrantStore(),
		origin: cfg.Origin, originHost: origin.Host, trustedProxy: cfg.TrustedProxy, catalog: cfg.Catalog,
	}
}

func (h *resourceHandler) extension() *host.Extension {
	return host.NewExtension().WithPublicRegister(h.registerDevice).WithRegister(h.registerBrowser)
}

func (h *resourceHandler) connectPath() string { return h.resource.Path + "/connect" }

func agentJSON(c fiber.Ctx, status int, code string) error {
	return c.Status(status).JSON(fiber.Map{fieldError: code})
}

func (h *resourceHandler) registerDevice(app *fiber.App) {
	// These routes are mounted before browser authentication. Confirmation
	// runs under the full admin middleware stack.
	path := h.resource.Path
	app.Post(path+"/describe", h.deviceOnly, h.describe)
	app.Post(path+"/pair", h.deviceOnly, h.start)
	app.Post(path+"/token", h.deviceOnly, h.token)
	if h.resource.Search != nil {
		app.Post(path+"/search", h.deviceOnly, h.search)
	}
	if h.resource.Detail != nil {
		app.Post(path+"/get", h.deviceOnly, h.get)
	}
}

func (h *resourceHandler) describe(c fiber.Ctx) error {
	if len(c.Body()) != 0 && !readAgentJSON(c, &struct{}{}) {
		return agentJSON(c, http.StatusBadRequest, "invalid_request")
	}
	if h.catalog.isProtected(h.resource.Path) {
		if len(c.Request().Header.PeekAll("Authorization")) == 0 {
			return c.JSON(h.catalog.describe(protectedDescription(h.resource.Path)))
		}
		if _, _, err := h.actor(c); err != nil {
			return agentFailure(c, err)
		}
	}
	return c.JSON(h.catalog.describe(h.resource.description()))
}

func (h *resourceHandler) deviceOnly(c fiber.Ctx) error {
	return h.checkDeviceBodyLimit(c, maxRequestSize)
}

func (h *resourceHandler) deviceBodyLimit(maxBytes int) fiber.Handler {
	return func(c fiber.Ctx) error { return h.checkDeviceBodyLimit(c, maxBytes) }
}

func (h *resourceHandler) checkDeviceBodyLimit(c fiber.Ctx, maxBytes int) error {
	c.Set("Cache-Control", "no-store")
	if !strings.EqualFold(c.Get("Host"), h.originHost) ||
		c.Get("Origin") != "" || c.Get("Cookie") != "" || c.Get("Sec-Fetch-Site") != "" {
		return agentJSON(c, 403, problemDenied)
	}
	if len(c.Body()) > maxBytes {
		return agentJSON(c, 413, "invalid_request")
	}
	return c.Next()
}

func readAgentJSON(c fiber.Ctx, dest any) bool {
	return readJSONObject(c, dest, maxRequestSize)
}

func readJSONObject(c fiber.Ctx, dest any, maxBytes int) bool {
	media, _, _ := mime.ParseMediaType(c.Get("Content-Type"))
	if media != "application/json" || len(c.Body()) > maxBytes || !bytes.HasPrefix(bytes.TrimSpace(c.Body()), []byte("{")) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(c.Body()))
	d.DisallowUnknownFields()
	return d.Decode(dest) == nil && errors.Is(d.Decode(new(any)), io.EOF)
}

func (h *resourceHandler) start(c fiber.Ctx) error {
	if len(c.Body()) != 0 && !readAgentJSON(c, &struct{}{}) {
		return agentJSON(c, 400, "invalid_request")
	}
	source, ok := h.pairingSource(c)
	if !ok {
		return agentJSON(c, http.StatusBadRequest, "invalid_request")
	}
	code, secret, ok := h.grants.start(source)
	if !ok {
		return agentJSON(c, 429, "too_many_requests")
	}
	return c.JSON(fiber.Map{
		fieldCode: code, fieldDeviceSecret: secret,
		fieldVerificationURL: h.origin + h.connectPath(), fieldExpiresIn: int(pairLifetime.Seconds()),
	})
}

func (h *resourceHandler) token(c fiber.Ctx) error {
	var request struct {
		Secret string `json:"device_secret"` //nolint:tagliatelle // Existing device protocol.
	}
	if !readAgentJSON(c, &request) || request.Secret == "" {
		return agentJSON(c, 400, "invalid_request")
	}
	token, seconds, status := h.grants.exchange(request.Secret)
	switch status {
	case http.StatusOK:
		return c.JSON(fiber.Map{"access_token": token, fieldExpiresIn: seconds})
	case http.StatusAccepted:
		return agentJSON(c, status, "authorization_pending")
	case http.StatusForbidden:
		return agentJSON(c, status, problemDenied)
	default:
		return agentJSON(c, status, "expired")
	}
}

func (h *resourceHandler) actor(c fiber.Ctx) (context.Context, host.Actor, error) {
	headers := c.Request().Header.PeekAll("Authorization")
	if len(headers) != 1 {
		return nil, host.Actor{}, host.ErrReadSessionEnded
	}
	token, ok := strings.CutPrefix(string(headers[0]), "Bearer ")
	if !ok || token == "" {
		return nil, host.Actor{}, host.ErrReadSessionEnded
	}
	grant, ok := h.grants.lookup(token)
	if ok {
		return h.authorizeReadGrant(c.Context(), grant)
	}
	if h.catalog == nil || h.catalog.shift == nil {
		return nil, host.Actor{}, host.ErrReadSessionEnded
	}
	store := h.catalog.shift
	grant, ok = store.readBearer(h.resource.Path, token)
	if !ok {
		return nil, host.Actor{}, host.ErrReadSessionEnded
	}
	ctx, actor, err := h.authorizeShiftRead(c.Context(), grant)
	if err != nil {
		owner := shiftOwner{actor: grant.owner, browser: grant.browser}
		path := h.resource.Path
		if errors.Is(err, host.ErrReadSessionEnded) &&
			store.endObservedLogin(grant.shiftID, path, grant.code, owner) == http.StatusGone {
			if cleanupErr := h.catalog.clearObservedShift(c.Context(), grant.shiftID, path); cleanupErr != nil {
				return nil, host.Actor{}, cleanupErr
			}
		}
		return nil, host.Actor{}, err
	}
	if _, ok := store.readBearer(h.resource.Path, token); !ok {
		return nil, host.Actor{}, host.ErrReadSessionEnded
	}
	return ctx, actor, nil
}

func (h *resourceHandler) authorizeShiftRead(ctx context.Context, grant readGrant) (context.Context, host.Actor, error) {
	policy, actor, err := h.resolveReadGrant(ctx, grant)
	if err == nil {
		var allowed bool
		allowed, err = h.checkShiftReadPermission(policy, actor)
		if err == nil && !allowed {
			err = host.ErrReadSessionDenied
		}
	}
	if errors.Is(err, host.ErrReadSessionDenied) {
		owner := shiftOwner{actor: grant.owner, browser: grant.browser}
		h.catalog.shift.revokeRead(h.resource.Path, grant.code, owner)
	}
	return policy, actor, err
}

func (h *resourceHandler) authorizeReadGrant(ctx context.Context, grant readGrant) (context.Context, host.Actor, error) {
	ctx, actor, err := h.resolveReadGrant(ctx, grant)
	if err != nil {
		return nil, host.Actor{}, err
	}
	if !h.canRead(ctx, actor) {
		return nil, host.Actor{}, host.ErrReadSessionDenied
	}
	return ctx, actor, nil
}

func (h *resourceHandler) resolveReadGrant(ctx context.Context, grant readGrant) (context.Context, host.Actor, error) {
	ctx, actor, err := h.resolveRead(integrationroles.WithCanonicalAuthorization(ctx), grant.binding)
	if err != nil {
		return nil, host.Actor{}, err
	}
	if actor != grant.owner {
		return nil, host.Actor{}, host.ErrReadSessionEnded
	}
	return ctx, actor, nil
}

type shiftReadPermissionChecker interface {
	CheckCanonicalSubjectPermission(ctx context.Context, subjectID string, key host.PermissionKey) (bool, error)
}

func (h *resourceHandler) checkShiftReadPermission(ctx context.Context, actor host.Actor) (bool, error) {
	roles := h.app.Unwrap().RolesService()
	if checker, ok := roles.(shiftReadPermissionChecker); ok {
		return checker.CheckCanonicalSubjectPermission(ctx, actor.SubjectID, h.resource.Permission)
	}
	// A custom boolean guard can authorize a read, but cannot establish that a
	// denial is definitive enough to retire the resource for the whole shift.
	if h.canRead(ctx, actor) {
		return true, nil
	}
	return false, errors.New("MCP work-shift permission check unavailable")
}

func (h *resourceHandler) canRead(ctx context.Context, actor host.Actor) bool {
	permission := h.resource.Permission
	return integrationroles.RolePreviewAllows(ctx, permission) &&
		h.app.Unwrap().RolesService().AdminCan(ctx, actor.AdminID, permission.Domain, permission.Action)
}

func agentFailure(c fiber.Ctx, err error) error {
	var fields crud.FieldErrors
	switch {
	case errors.Is(err, host.ErrExternalRecoveryRequired):
		return agentJSON(c, http.StatusConflict, "browser_refresh_required")
	case errors.Is(err, host.ErrReadSessionEnded):
		return agentJSON(c, 401, problemAuthorizationRequired)
	case errors.Is(err, host.ErrReadSessionDenied), errors.Is(err, crud.ErrDenied):
		return agentJSON(c, 403, problemDenied)
	case errors.Is(err, crud.ErrNotFound):
		return agentJSON(c, 404, problemNotFound)
	case errors.Is(err, crud.ErrInvalidQuery), errors.As(err, &fields):
		return agentJSON(c, 422, "invalid_request")
	default:
		return agentJSON(c, 503, problemUnavailable)
	}
}

func (h *resourceHandler) search(c fiber.Ctx) error {
	ctx, actor, err := h.actor(c)
	if err != nil {
		return agentFailure(c, err)
	}
	var request map[string]json.RawMessage
	if !readAgentJSON(c, &request) {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	result, err := h.searchRecords(ctx, actor, request)
	if err != nil {
		return agentFailure(c, err)
	}
	return c.JSON(result)
}

func (h *resourceHandler) searchRecords(
	ctx context.Context, actor host.Actor, request map[string]json.RawMessage,
) (searchOutput, error) {
	filters, ok := h.resource.Search.filters(request)
	if !ok {
		return searchOutput{}, crud.ErrInvalidQuery
	}
	rows, total, err := h.reader.List(ctx, actor, filters)
	if err != nil {
		return searchOutput{}, err
	}
	if len(rows) > filters.Limit || total < len(rows) {
		return searchOutput{}, errInvalidReadResult
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		item, ok := project(row, h.resource.Search.Fields)
		if !ok {
			return searchOutput{}, errInvalidReadResult
		}
		items = append(items, item)
	}
	return searchOutput{Rows: items, Total: total}, nil
}

func (h *resourceHandler) get(c fiber.Ctx) error {
	ctx, actor, err := h.actor(c)
	if err != nil {
		return agentFailure(c, err)
	}
	var request map[string]json.RawMessage
	if !readAgentJSON(c, &request) {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	result, err := h.getRecord(ctx, actor, request)
	if err != nil {
		return agentFailure(c, err)
	}
	return c.JSON(result)
}

func (h *resourceHandler) getRecord(
	ctx context.Context, actor host.Actor, request map[string]json.RawMessage,
) (map[string]any, error) {
	id, ok := h.resource.Detail.recordID(request)
	if !ok {
		return nil, crud.ErrInvalidQuery
	}
	row, err := h.reader.Get(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	result, ok := project(row, h.resource.Detail.Fields)
	if !ok || row.ID != id {
		return nil, errInvalidReadResult
	}
	return result, nil
}

// Projection validates each declared JSON scalar. Other Data values are never
// marshaled, so nested values and fields omitted from the declaration stay private.
func project(row Record, fields []Field) (map[string]any, bool) {
	if !validRecordID(row.ID) {
		return nil, false
	}
	out := make(map[string]any, len(fields)+1)
	out["id"] = row.ID
	for _, field := range fields {
		raw, err := json.Marshal(row.Data[field.Key])
		if err != nil {
			return nil, false
		}
		if field.Nullable && bytes.Equal(raw, []byte("null")) {
			out[field.Key] = nil
			continue
		}
		if _, ok := field.Kind.parse(raw); !ok {
			return nil, false
		}
		out[field.Key] = json.RawMessage(raw)
	}
	return out, true
}

func (h *resourceHandler) registerBrowser(app *fiber.App) {
	permission := h.resource.Permission
	group := app.Group(h.connectPath())
	guard := h.app.Guard(permission.Domain, permission.Action)
	group.Get("", h.connect, guard, h.connectWithPermission)
	group.Post("", h.decide, guard, h.approve)
}

func (h *resourceHandler) connect(c fiber.Ctx) error {
	actor, ok := h.app.CurrentActor(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	// An operator can still inspect or close their own existing grants
	// after losing permission to read the resource.
	if grants := h.grants.active(actor); len(grants) != 0 {
		return h.renderConnect(c, grants)
	}
	c.SetContext(integrationroles.WithCanonicalAuthorization(c.Context()))
	return c.Next()
}

func (h *resourceHandler) connectWithPermission(c fiber.Ctx) error {
	actor, ok := h.app.CurrentActor(c)
	if !ok || !h.canRead(c.Context(), actor) {
		return fiber.ErrForbidden
	}
	return h.renderConnect(c, h.grants.active(actor))
}

func (h *resourceHandler) renderConnect(c fiber.Ctx, grants []string) error {
	consent := h.resource.Consent
	if consent.Title == "" {
		consent.Title = h.resource.Name
	}
	if consent.Description == "" {
		consent.Description = h.resource.Description
	}
	c.Set("Cache-Control", "no-store")
	c.Set("Referrer-Policy", "same-origin")
	return h.app.Render(c, approvalPage, map[string]any{
		propGrants: grants, propConnectPath: h.connectPath(), propTitle: consent.Title,
		propDescription: consent.Description, "backHref": consent.BackHref, "backText": consent.BackText,
	})
}

type approvalCodeKey struct{}

func (h *resourceHandler) decide(c fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	actor, ok := h.app.CurrentActor(c)
	if !ok || c.Get("Origin") != h.origin {
		return agentJSON(c, 403, problemDenied)
	}
	var request struct {
		Code     string `json:"code"`
		Decision string `json:"decision"`
	}
	if !readAgentJSON(c, &request) || len(request.Code) != 11 {
		return agentJSON(c, 422, "invalid_request")
	}
	code := strings.ToUpper(request.Code)
	var updated bool
	switch request.Decision {
	case decisionApprove:
		c.SetContext(integrationroles.WithCanonicalAuthorization(c.Context()))
		c.Locals(approvalCodeKey{}, code)
		return c.Next()
	case "deny":
		updated = h.grants.decide(code, false, actor, host.ReadSessionBinding{})
	case "revoke":
		updated = h.grants.revoke(code, actor)
	default:
		return agentJSON(c, 422, "invalid_request")
	}
	return h.decisionResult(c, actor, updated)
}

func (h *resourceHandler) approve(c fiber.Ctx) error {
	actor, ok := h.app.CurrentActor(c)
	if !ok {
		return agentFailure(c, host.ErrReadSessionDenied)
	}
	bind := h.app.BindDelegatedRead
	if h.resource.AllowExternalSessions {
		bind = h.app.BindDelegatedReadWithExternal
	}
	binding, err := bind(c)
	if err != nil {
		return agentFailure(c, err)
	}
	if !h.canRead(c.Context(), actor) {
		return agentFailure(c, host.ErrReadSessionDenied)
	}
	code, _ := c.Locals(approvalCodeKey{}).(string)
	return h.decisionResult(c, actor, h.grants.decide(code, true, actor, binding))
}

func (h *resourceHandler) decisionResult(c fiber.Ctx, actor host.Actor, updated bool) error {
	if !updated {
		return agentJSON(c, 404, problemNotFound)
	}
	return c.JSON(fiber.Map{propGrants: h.grants.active(actor)})
}
