package mcp

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/extractors"

	"github.com/assurrussa/goadmin/host"
)

const (
	shiftVerifySuffix   = "/verify"
	shiftApproveSuffix  = "/approve"
	shiftDenySuffix     = "/deny"
	shiftStatusSuffix   = "/status/:id"
	shiftMaxRequest     = shiftMaxPaths * maxRequestSize
	shiftCleanupTimeout = 5 * time.Second
)

type shiftHandler struct {
	catalogHandler
	device resourceHandler
}

type shiftConsentResource struct {
	OperationDescriptor
	Path        string        `json:"path"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Confirmed   bool          `json:"confirmed"`
	Tools       []catalogTool `json:"tools"`
}

type shiftVerifyOutput struct {
	ConsentID               string                 `json:"consent_id"`      //nolint:tagliatelle // Browser consent protocol.
	RememberClient          bool                   `json:"remember_client"` //nolint:tagliatelle // Browser consent protocol.
	Resources               []shiftConsentResource `json:"resources"`
	ExpiresAt               time.Time              `json:"expires_at"`                 //nolint:tagliatelle // Consent wire.
	ExpectedAccessExpiresAt time.Time              `json:"expected_access_expires_at"` //nolint:tagliatelle // Consent wire.
}

func shiftRoutes() []string {
	return []string{
		"GET " + shiftConsentPath,
		"POST " + shiftConsentPath + shiftVerifySuffix,
		"POST " + shiftConsentPath + shiftApproveSuffix,
		"POST " + shiftConsentPath + shiftDenySuffix,
		"GET " + shiftConsentPath + shiftStatusSuffix,
		"POST " + shiftDevicePath + "/pair",
		"POST " + shiftDevicePath + "/remember",
		"POST " + shiftDevicePath + "/token",
		"POST " + shiftDevicePath + "/challenge",
		"POST " + shiftDevicePath + "/renew",
	}
}

func (h shiftHandler) registerBrowser(app *fiber.App) {
	group := app.Group(shiftConsentPath, h.browserHeaders)
	group.Get("", h.page)
	group.Post(shiftVerifySuffix, h.sameOrigin, h.verify)
	group.Post(shiftApproveSuffix, h.sameOrigin, h.approve)
	group.Post(shiftDenySuffix, h.sameOrigin, h.deny)
	group.Get(shiftStatusSuffix, h.status)
}

func (h shiftHandler) registerDevice(app *fiber.App) {
	app.Post(shiftDevicePath+"/pair", h.device.deviceBodyLimit(shiftMaxRequest), h.pair)
	app.Post(shiftDevicePath+"/remember", h.device.deviceOnly, h.remember)
	app.Post(shiftDevicePath+"/token", h.device.deviceOnly, h.token)
	app.Post(shiftDevicePath+"/challenge", h.device.deviceOnly, h.challenge)
	app.Post(shiftDevicePath+"/renew", h.device.deviceOnly, h.renew)
}

func (h shiftHandler) browserHeaders(c fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Referrer-Policy", "same-origin")
	c.Set("X-Frame-Options", "DENY")
	c.Set("X-Content-Type-Options", "nosniff")
	if len(c.Request().Header.PeekAll("Authorization")) != 0 {
		return agentJSON(c, http.StatusForbidden, problemDenied)
	}
	return c.Next()
}

func (h shiftHandler) nativeLogout(c fiber.Ctx) error {
	if !isNativeLogout(c) {
		return c.Next()
	}
	store := h.app.Unwrap().Session()
	if store == nil || store.Extractor.Source != extractors.SourceCookie {
		return c.Next()
	}
	name := store.Extractor.Key
	cookie := c.Cookies(name)
	err := c.Next()
	if cookie != "" && nativeCookieCleared(c, name) {
		h.catalog.shift.endBrowser(host.CSRFSessionBinding(cookie))
	}
	return err
}

func (h shiftHandler) page(c fiber.Ctx) error {
	if _, err := h.session(c); err != nil {
		return err
	}
	return h.app.Render(c, "agent/ShiftConsent", map[string]any{propConnectPath: shiftConsentPath})
}

func (s *catalogSession) shiftOwner() (shiftOwner, bool) {
	store := s.app.Unwrap().Session()
	if store == nil || store.Extractor.Source != extractors.SourceCookie {
		return shiftOwner{}, false
	}
	cookie := s.ctx.Cookies(store.Extractor.Key)
	if cookie == "" {
		return shiftOwner{}, false
	}
	return shiftOwner{actor: s.actor, browser: host.CSRFSessionBinding(cookie)}, true
}

func (h shiftHandler) verify(c fiber.Ctx) error {
	var in struct {
		Code      string `json:"code"`
		ConsentID string `json:"consent_id"` //nolint:tagliatelle // Browser consent protocol.
	}
	if !readAgentJSON(c, &in) || !codePattern.MatchString(normalizedShiftCode(in.Code)) ||
		(in.ConsentID != "" && !validShiftID(in.ConsentID)) {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	session, err := h.session(c)
	if err != nil {
		return err
	}
	owner, ok := session.shiftOwner()
	if !ok {
		return agentJSON(c, http.StatusForbidden, problemDenied)
	}
	if login := session.login(true); login.err != nil {
		return shiftBrowserAuthFailure(c, login.err)
	}
	code := normalizedShiftCode(in.Code)
	store := h.catalog.shift
	consent, ok := store.requested(code, owner)
	if !ok || (in.ConsentID != "" && in.ConsentID != consent.id) {
		return agentJSON(c, http.StatusNotFound, problemNotFound)
	}
	resources := make([]shiftConsentResource, 0, len(consent.paths))
	eligible := make([]string, 0, len(consent.paths))
	for _, path := range consent.paths {
		entry := h.catalog.entries[path]
		allowed, authErr := entry.handler.shiftAvailable(session)
		if authErr != nil && !catalogDenied(authErr) {
			return shiftBrowserAuthFailure(c, authErr)
		}
		if !allowed {
			continue
		}
		eligible = append(eligible, path)
		resources = append(resources, shiftConsentResource{
			OperationDescriptor: entry.operation,
			Path:                path, Title: entry.title, Description: entry.description, Confirmed: entry.confirmed, Tools: entry.tools,
		})
	}
	if len(eligible) == 0 && in.ConsentID == "" {
		return agentJSON(c, http.StatusConflict, problemDenied)
	}
	consent, ok = store.verify(consent.id, owner, eligible)
	if !ok {
		return agentJSON(c, http.StatusNotFound, problemNotFound)
	}
	return c.JSON(shiftVerifyOutput{
		ConsentID: consent.id, RememberClient: consent.remember, Resources: resources, ExpiresAt: consent.expires,
		ExpectedAccessExpiresAt: store.now().Add(shiftLifetime),
	})
}

func shiftBrowserAuthFailure(c fiber.Ctx, err error) error {
	if err == nil || catalogDenied(err) {
		return agentJSON(c, http.StatusConflict, problemDenied)
	}
	return agentJSON(c, http.StatusServiceUnavailable, problemUnavailable)
}

func (h shiftHandler) approve(c fiber.Ctx) error {
	var in struct {
		ConsentID string   `json:"consent_id"` //nolint:tagliatelle // Browser consent protocol.
		Paths     []string `json:"paths"`
		Delegated []string `json:"delegated,omitempty"`
	}
	if !readJSONObject(c, &in, shiftMaxRequest) || !validShiftID(in.ConsentID) || !h.validPaths(in.Paths) {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	if !h.catalog.acceptsDelegatedConsent(in.Paths, in.Delegated) {
		return agentJSON(c, http.StatusConflict, problemDenied)
	}
	session, err := h.session(c)
	if err != nil {
		return err
	}
	owner, ok := session.shiftOwner()
	if !ok {
		return agentJSON(c, http.StatusForbidden, problemDenied)
	}
	store := h.catalog.shift
	paths := in.Paths
	slices.Sort(paths)
	if out, status := store.checkApproval(in.ConsentID, owner, paths); status != http.StatusAccepted {
		return shiftBrowserDecision(c, out, status)
	}
	grants, actions, err := h.approveGrants(paths, session)
	if err != nil {
		return shiftBrowserAuthFailure(c, err)
	}
	if len(actions) != 0 {
		release, err := h.authorizeActions(c.Context(), owner.browser, actions, grants)
		defer release()
		if err != nil {
			return shiftBrowserAuthFailure(c, err)
		}
	}
	out, status := store.approve(in.ConsentID, owner, grants)
	return shiftBrowserDecision(c, out, status)
}

// Transaction before login fences matches proposal and confirmation, including
// when transactions waiting for another fence have saturated the pool.
func (h shiftHandler) authorizeActions(
	ctx context.Context, browser string, actions []*actionHandler, grants map[string]*shiftGrant,
) (func(), error) {
	var releases []func()
	release := func() {
		for _, unlock := range slices.Backward(releases) {
			unlock()
		}
	}
	err := h.app.TxManager().RunInTx(ctx, func(ctx context.Context) error {
		for _, action := range actions {
			ready, unlock := action.fences.acquire(browser)
			releases = append(releases, unlock)
			if !ready {
				return host.ErrReadSessionDenied
			}
		}
		for _, action := range actions {
			if _, err := action.sessionDeadline(ctx, grants[action.action.Path].binding); err != nil {
				return err
			}
		}
		return nil
	})
	return release, err
}

func (h shiftHandler) approveGrants(paths []string, session *catalogSession) (map[string]*shiftGrant, []*actionHandler, error) {
	grants := make(map[string]*shiftGrant, len(paths))
	var actions []*actionHandler
	for _, path := range paths {
		entry := h.catalog.entries[path]
		login := entry.handler.shiftBinding(session)
		if login.err != nil {
			return nil, nil, login.err
		}
		if action, ok := entry.handler.(*actionHandler); ok {
			actions = append(actions, action)
		} else {
			allowed, authErr := entry.handler.shiftAvailable(session)
			if authErr != nil {
				return nil, nil, authErr
			}
			if !allowed {
				return nil, nil, host.ErrReadSessionDenied
			}
		}
		grants[path] = &shiftGrant{binding: login.binding, confirmed: entry.confirmed, operation: entry.operation}
	}
	return grants, actions, nil
}

func (h shiftHandler) deny(c fiber.Ctx) error {
	var in struct {
		ConsentID string `json:"consent_id"` //nolint:tagliatelle // Browser consent protocol.
	}
	if !readAgentJSON(c, &in) || !validShiftID(in.ConsentID) {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	session, err := h.session(c)
	if err != nil {
		return err
	}
	owner, ok := session.shiftOwner()
	if !ok {
		return agentJSON(c, http.StatusForbidden, problemDenied)
	}
	out, status := h.catalog.shift.deny(in.ConsentID, owner)
	return shiftBrowserDecision(c, out, status)
}

func (h shiftHandler) status(c fiber.Ctx) error {
	session, err := h.session(c)
	if err != nil {
		return err
	}
	owner, ok := session.shiftOwner()
	id := c.Params("id")
	if !ok || !validShiftID(id) {
		return agentJSON(c, http.StatusNotFound, problemNotFound)
	}
	out, ok := h.catalog.shift.status(id, owner)
	if !ok {
		return agentJSON(c, http.StatusNotFound, problemNotFound)
	}
	return c.JSON(out)
}

func shiftBrowserDecision(c fiber.Ctx, out shiftDecision, status int) error {
	switch status {
	case http.StatusOK:
		return c.JSON(out)
	case http.StatusNotFound:
		return agentJSON(c, status, problemNotFound)
	case http.StatusTooManyRequests:
		return agentJSON(c, status, "too_many_requests")
	default:
		return agentJSON(c, status, "scope_changed")
	}
}

func (h shiftHandler) validPaths(paths []string) bool {
	if len(paths) == 0 || len(paths) > shiftMaxPaths {
		return false
	}
	seen := make(map[string]bool, len(paths))
	for _, path := range paths {
		if seen[path] || h.catalog.entries[path] == nil {
			return false
		}
		seen[path] = true
	}
	return true
}

func validShiftID(raw string) bool {
	_, ok := shiftDecode(raw, shiftSecretSize)
	return ok
}

func (h shiftHandler) pair(c fiber.Ctx) error {
	var in shiftPairInput
	if !readJSONObject(c, &in, shiftMaxRequest) || !h.validPaths(in.Paths) {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	key, keyOK := shiftDecode(in.PublicKey, ed25519.PublicKeySize)
	source, sourceOK := h.device.pairingSource(c)
	if !keyOK || !sourceOK {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	code, secret, ok := h.catalog.shift.start(source, in.Paths, key, false)
	if !ok {
		return agentJSON(c, http.StatusTooManyRequests, "too_many_requests")
	}
	return c.JSON(gatewayPairing{
		Code: code, DeviceSecret: secret, VerificationURL: h.catalog.origin.String() + shiftConsentPath,
		ExpiresIn: int(pairLifetime.Seconds()),
	})
}

func (h shiftHandler) remember(c fiber.Ctx) error {
	var in shiftExchangeInput
	if !readAgentJSON(c, &in) || !validShiftID(in.DeviceSecret) {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	if !h.catalog.shift.markRemembered(in.DeviceSecret) {
		return shiftDeviceFailure(c, http.StatusGone)
	}
	return c.Status(http.StatusNoContent).Send(nil)
}

func (h shiftHandler) token(c fiber.Ctx) error {
	var in shiftExchangeInput
	if !readAgentJSON(c, &in) || !validShiftID(in.DeviceSecret) {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	out, status := h.catalog.shift.exchange(in.DeviceSecret)
	if status != http.StatusOK {
		return shiftDeviceFailure(c, status)
	}
	return c.JSON(out)
}

func (h shiftHandler) challenge(c fiber.Ctx) error {
	var in shiftChallengeInput
	if !readAgentJSON(c, &in) || !validShiftID(in.ShiftID) || !pathPattern.MatchString(in.Path) {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	challenge, status := h.catalog.shift.challenge(in)
	if status == http.StatusGone {
		status = h.catalog.endedDeviceShift(c.Context(), in.ShiftID, in.Path)
	}
	if status != http.StatusOK {
		return shiftDeviceFailure(c, status)
	}
	return c.JSON(shiftChallengeOutput{Challenge: challenge})
}

func (h shiftHandler) renew(c fiber.Ctx) error {
	var in shiftRenewInput
	if !readAgentJSON(c, &in) || !validShiftID(in.ShiftID) || !validShiftID(in.Challenge) || !pathPattern.MatchString(in.Path) {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	signature, ok := shiftDecode(in.Signature, ed25519.SignatureSize)
	if !ok {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	store := h.catalog.shift
	authorization, status := store.authorizeRenewal(in, signature)
	if status == http.StatusGone {
		status = h.catalog.endedDeviceShift(c.Context(), in.ShiftID, in.Path)
	}
	if status != http.StatusOK {
		return shiftDeviceFailure(c, status)
	}
	err := h.catalog.entries[in.Path].handler.renewShift(c.Context(), authorization)
	switch {
	case err == nil:
	case errors.Is(err, host.ErrExternalRecoveryRequired):
		return agentJSON(c, http.StatusConflict, "browser_refresh_required")
	case errors.Is(err, host.ErrReadSessionEnded):
		status := store.endRenewal(in, authorization)
		if status == http.StatusGone {
			status = h.catalog.endedDeviceShift(c.Context(), in.ShiftID, in.Path)
		}
		return shiftDeviceFailure(c, status)
	case errors.Is(err, host.ErrReadSessionDenied):
		return shiftDeviceFailure(c, http.StatusForbidden)
	default:
		return shiftDeviceFailure(c, http.StatusServiceUnavailable)
	}
	out, status := store.issue(in, authorization)
	if status != http.StatusOK {
		return shiftDeviceFailure(c, status)
	}
	return c.JSON(out)
}

func (c *Catalog) endedDeviceShift(ctx context.Context, shiftID, path string) int {
	return completeEndedDeviceShift(ctx, c.shift, shiftID, path, func(ctx context.Context, retired shiftRetirement) error {
		entry := c.entries[retired.path]
		if entry == nil {
			return errors.New("MCP shift action cleanup entry is unavailable")
		}
		action, ok := entry.handler.(*actionHandler)
		if !ok {
			return errors.New("MCP shift action cleanup handler is unavailable")
		}
		return expireEndedShiftAction(ctx, &action.fences, retired.grant, action.clearRetired)
	})
}

func (c *Catalog) clearObservedShift(ctx context.Context, shiftID, path string) error {
	if c.endedDeviceShift(ctx, shiftID, path) == http.StatusServiceUnavailable {
		return errors.New("MCP shift action cleanup remains pending")
	}
	return nil
}

func expireEndedShiftAction(
	ctx context.Context, fences *actionLoginFences, grant actionGrant, expire func(context.Context, []actionGrant) error,
) error {
	// Any proposal that already passed authorization holds this fence through
	// commit. Wait for it before expiring rows, then release before taking a
	// database connection. New proposals cannot resolve the retired grant.
	_, release := fences.acquire(grant.browser)
	release()
	return expire(ctx, []actionGrant{grant})
}

func completeEndedDeviceShift(
	ctx context.Context, store *shiftStore, shiftID, path string, expire func(context.Context, shiftRetirement) error,
) int {
	retired, pending := store.beginDeviceCleanup(shiftID, path)
	if !pending {
		return http.StatusGone
	}
	if len(retired) == 0 {
		return http.StatusServiceUnavailable
	}
	defer store.finishDeviceCleanup(shiftID)
	ctx, cancel := context.WithTimeout(ctx, shiftCleanupTimeout)
	defer cancel()
	status := http.StatusGone
	for _, action := range retired {
		if err := expire(ctx, action); err != nil {
			status = http.StatusServiceUnavailable
		}
	}
	return status
}

func shiftDeviceFailure(c fiber.Ctx, status int) error {
	switch status {
	case http.StatusAccepted:
		return agentJSON(c, status, "authorization_pending")
	case http.StatusForbidden:
		return agentJSON(c, status, problemDenied)
	case http.StatusGone:
		return agentJSON(c, status, problemExpired)
	case http.StatusConflict:
		return agentJSON(c, status, "challenge_expired")
	case http.StatusTooManyRequests:
		return agentJSON(c, status, "too_many_requests")
	default:
		return agentJSON(c, status, problemUnavailable)
	}
}

func (h *resourceHandler) shiftBinding(s *catalogSession) catalogLogin {
	return s.login(h.resource.AllowExternalSessions)
}

func (h *resourceHandler) shiftAvailable(s *catalogSession) (bool, error) {
	if login := h.shiftBinding(s); login.err != nil {
		return false, login.err
	}
	return h.checkShiftReadPermission(s.ctx.Context(), s.actor)
}

func (h *resourceHandler) renewShift(ctx context.Context, authorization shiftRenewal) error {
	grant := readGrant{
		code: authorization.grantID, owner: authorization.owner.actor,
		browser: authorization.owner.browser, binding: authorization.binding,
	}
	_, _, err := h.authorizeShiftRead(ctx, grant)
	return err
}

func (h *actionHandler) shiftBinding(s *catalogSession) catalogLogin {
	return s.login(false)
}

func (h *actionHandler) shiftAvailable(s *catalogSession) (bool, error) {
	if h.delegated != nil && h.delegated.RemoteOnly {
		return false, nil
	}
	return h.available(s)
}

func (h *actionHandler) renewShift(ctx context.Context, authorization shiftRenewal) error {
	if !h.acceptsGrant(authorization.operation) {
		return host.ErrReadSessionDenied
	}
	err := h.checkSession(ctx, authorization.binding)
	if errors.Is(err, host.ErrReadSessionDenied) {
		if revokeErr := h.revoke(ctx, authorization.owner.browser, authorization.grantID); revokeErr != nil {
			return revokeErr
		}
	}
	return err
}

func normalizedShiftCode(value string) string { return strings.ToUpper(strings.TrimSpace(value)) }
