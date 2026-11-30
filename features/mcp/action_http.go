package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/host"
)

type actionHandler struct {
	delegated   *DelegatedOperation
	app         *host.App
	action      Action
	store       actionStore
	origin      *url.URL
	sessionName string
	device      resourceHandler
	grants      *actionPairings
	fences      actionLoginFences
	catalog     *Catalog
}

func (h *actionHandler) registerDevice(app *fiber.App) {
	path := h.action.Path
	app.Post(path+"/describe", h.device.deviceOnly, func(c fiber.Ctx) error {
		d := h.action.describe()
		if h.delegated != nil {
			if len(c.Request().Header.PeekAll("Authorization")) == 0 {
				return c.JSON(h.catalog.describe(protectedDescription(path)))
			}
			if _, err := h.bearer(c); err != nil {
				return actionFailure(c, err)
			}
			d.Version, d.Action.Policy = 3, PolicyDelegated
		}
		return c.JSON(h.catalog.describe(d))
	})
	if h.delegated != nil {
		app.Post(path+"/execute", h.device.deviceOnly, h.executeDelegated)
		app.Post(path+"/status", h.device.deviceOnly, h.lookupDelegated)
		return
	}
	app.Post(path+"/pair", h.device.deviceOnly, h.pair)
	app.Post(path+"/token", h.device.deviceOnly, h.token)
	app.Post(path+"/propose", h.device.deviceOnly, h.propose)
	app.Post(path+"/status", h.device.deviceOnly, h.status)
}

func (h *actionHandler) pair(c fiber.Ctx) error {
	if !readAgentJSON(c, &struct{}{}) {
		return agentJSON(c, 400, "invalid_request")
	}
	source, ok := h.device.pairingSource(c)
	if !ok {
		return agentJSON(c, 400, "invalid_request")
	}
	code, secret, ok := h.grants.start(source)
	if !ok {
		return agentJSON(c, 429, "too_many_requests")
	}
	return c.JSON(fiber.Map{
		fieldCode: code, fieldDeviceSecret: secret, fieldVerificationURL: h.origin.String() + h.action.Path + "/connect",
		fieldExpiresIn: int(actionPairTTL.Seconds()),
	})
}

func (h *actionHandler) token(c fiber.Ctx) error {
	var in struct {
		Secret string `json:"device_secret"` //nolint:tagliatelle // Existing device protocol.
	}
	if !readAgentJSON(c, &in) || in.Secret == "" {
		return agentJSON(c, 422, "invalid_request")
	}
	grant, token, seconds, status := h.grants.exchange(in.Secret)
	switch status {
	case http.StatusOK:
		if err := h.checkGrant(c.Context(), grant); err != nil {
			return actionFailure(c, err)
		}
		return c.JSON(fiber.Map{"access_token": token, fieldExpiresIn: seconds})
	case http.StatusAccepted:
		return agentJSON(c, status, "authorization_pending")
	default:
		return agentJSON(c, status, "expired")
	}
}

func (h *actionHandler) bound(id string) (actionGrant, bool) {
	grant, ok := h.grants.bound(id)
	if !ok && h.catalog != nil && h.catalog.shift != nil {
		return h.catalog.shift.actionBound(h.action.Path, id)
	}
	return grant, ok
}

func (h *actionHandler) checkGrant(ctx context.Context, g actionGrant) error {
	if !h.acceptsGrant(g.operation) {
		return host.ErrReadSessionDenied
	}
	if _, ok := h.bound(g.id); !ok {
		return host.ErrReadSessionEnded
	}
	err := h.checkSession(ctx, g.session)
	if g.shiftID != "" && errors.Is(err, host.ErrReadSessionEnded) {
		cleanup := h.retireUnavailableShiftGrant(g, err)
		if expireErr := h.clearGrantCleanup(ctx, cleanup); expireErr != nil {
			return expireErr
		}
	} else if errors.Is(err, host.ErrReadSessionEnded) || errors.Is(err, host.ErrReadSessionDenied) {
		if expireErr := h.revoke(ctx, g.browser, g.id); expireErr != nil {
			return expireErr
		}
	}
	if err == nil {
		if h.delegated != nil && !h.currentDelegatedBearer(g) {
			return host.ErrReadSessionEnded
		}
		if _, ok := h.bound(g.id); !ok {
			return host.ErrReadSessionEnded
		}
	}
	return err
}

func (h *actionHandler) acceptsGrant(granted OperationDescriptor) bool {
	if h.delegated == nil {
		return granted.Policy == "" || granted.Policy == PolicyConfirmed
	}
	return granted.Policy == PolicyDelegated && granted == h.catalog.entries[h.action.Path].operation
}

func (h *actionHandler) revoke(ctx context.Context, browser, id string) error {
	_, err := h.revokeConnection(ctx, browser, id)
	return err
}

func (h *actionHandler) revokeConnection(ctx context.Context, browser, id string) (bool, error) {
	_, release := h.fences.acquire(browser)
	retired, found := h.retireConnections(browser, id)
	release()
	return found, h.clearRetired(ctx, retired)
}

// Caller holds the login fence. Durable request cleanup takes place after its release.
func (h *actionHandler) retireConnections(browser, id string) ([]actionGrant, bool) {
	retired, found := h.grants.revokeConnection(browser, id)
	if h.catalog != nil && h.catalog.shift != nil {
		shiftRetired, shiftFound := h.catalog.shift.retireAction(h.action.Path, browser, id)
		retired = append(retired, shiftRetired...)
		found = found || shiftFound
	}
	return retired, found
}

type actionGrantCleanup struct {
	endedShift string
	retired    []actionGrant
}

// A path denial can retire only that path and requires its login fence. A
// canonical login end retires the whole shift and invalidates all new work.
// Both branches defer database cleanup until after fences and transactions.
func (h *actionHandler) retireUnavailableShiftGrant(grant actionGrant, err error) actionGrantCleanup {
	if grant.shiftID == "" {
		return actionGrantCleanup{}
	}
	path := h.action.Path
	switch {
	case errors.Is(err, host.ErrReadSessionEnded):
		owner := shiftOwner{actor: grant.actor, browser: grant.browser}
		if h.catalog.shift.endObservedLogin(grant.shiftID, path, grant.id, owner) == http.StatusGone {
			return actionGrantCleanup{endedShift: grant.shiftID}
		}
	case errors.Is(err, host.ErrReadSessionDenied):
		retired, _ := h.catalog.shift.retireAction(path, grant.browser, grant.id)
		return actionGrantCleanup{retired: retired}
	}
	return actionGrantCleanup{}
}

func (h *actionHandler) clearGrantCleanup(ctx context.Context, cleanup actionGrantCleanup) error {
	if cleanup.endedShift != "" {
		return h.catalog.clearObservedShift(ctx, cleanup.endedShift, h.action.Path)
	}
	return h.clearRetired(ctx, cleanup.retired)
}

func (h *actionHandler) clearRetired(ctx context.Context, retired []actionGrant) error {
	if len(retired) == 0 {
		return nil
	}
	if err := h.store.expireBindings(ctx, retired); err != nil {
		return err
	}
	h.grants.cleared(retired)
	if h.catalog != nil && h.catalog.shift != nil {
		h.catalog.shift.clearRetired(retired)
	}
	return nil
}

func (h *actionHandler) checkSession(ctx context.Context, binding host.ReadSessionBinding) error {
	return h.app.TxManager().RunInTx(ctx, func(txctx context.Context) error {
		_, err := h.sessionDeadline(txctx, binding)
		return err
	})
}

func (h *actionHandler) sessionDeadline(ctx context.Context, binding host.ReadSessionBinding) (time.Time, error) {
	return h.app.Unwrap().AdminAuth().ConfirmedActionDeadline(ctx, binding, h.action.Permissions)
}

func (h *actionHandler) bearer(c fiber.Ctx) (actionGrant, error) {
	values := c.Request().Header.PeekAll("Authorization")
	if len(values) != 1 {
		return actionGrant{}, host.ErrReadSessionEnded
	}
	token, ok := strings.CutPrefix(string(values[0]), "Bearer ")
	if !ok {
		return actionGrant{}, host.ErrReadSessionEnded
	}
	g, ok := h.grants.bearer(token)
	if !ok && h.catalog != nil && h.catalog.shift != nil {
		g, ok = h.catalog.shift.actionBearer(h.action.Path, token)
	}
	if !ok {
		return actionGrant{}, host.ErrReadSessionEnded
	}
	return g, h.checkGrant(c.Context(), g)
}

func canonicalActionID(s string) bool { id, err := actionRequestID(s); return err == nil && id == s }

func (h *actionHandler) propose(c fiber.Ctx) error {
	g, err := h.bearer(c)
	if err != nil {
		return actionFailure(c, err)
	}
	var in map[string]json.RawMessage
	if !readAgentJSON(c, &in) {
		return agentJSON(c, 422, "invalid_request")
	}
	var id string
	if json.Unmarshal(in[fieldRequestID], &id) != nil || !canonicalActionID(id) {
		return agentJSON(c, 422, "invalid_request")
	}
	delete(in, fieldRequestID)
	release := func() {}
	defer func() { release() }()
	var cleanup actionGrantCleanup
	proposal := actionProposal{RequestID: id, Input: in, BindingID: g.id, ExpiresAt: g.deadline}
	r, err := h.store.propose(c.Context(), g.actor, proposal, func(ctx context.Context, _ ActionTx) (time.Time, error) {
		var ready bool
		ready, release = h.fences.acquire(g.browser)
		if !ready {
			return time.Time{}, errActionTransition
		}
		return h.checkGrantInTx(ctx, g, &cleanup)
	})
	release()
	release = func() {}
	if expireErr := h.clearGrantCleanup(c.Context(), cleanup); expireErr != nil {
		return actionFailure(c, expireErr)
	}
	if err != nil {
		if g.shiftID == "" && (errors.Is(err, host.ErrReadSessionEnded) || errors.Is(err, host.ErrReadSessionDenied)) {
			if expireErr := h.revoke(c.Context(), g.browser, g.id); expireErr != nil {
				return actionFailure(c, expireErr)
			}
		}
		return actionFailure(c, err)
	}
	return h.sendResult(c, g, r)
}

func (h *actionHandler) checkGrantInTx(ctx context.Context, g actionGrant, cleanup *actionGrantCleanup) (time.Time, error) {
	if _, ok := h.bound(g.id); !ok {
		return time.Time{}, host.ErrReadSessionEnded
	}
	deadline, err := h.sessionDeadline(ctx, g.session)
	if err != nil {
		*cleanup = h.retireUnavailableShiftGrant(g, err)
		return time.Time{}, err
	}
	if !h.grants.now().Before(g.deadline) {
		return time.Time{}, host.ErrReadSessionEnded
	}
	if g.deadline.Before(deadline) {
		deadline = g.deadline
	}
	return deadline, nil
}

func (h *actionHandler) status(c fiber.Ctx) error {
	g, err := h.bearer(c)
	if err != nil {
		return actionFailure(c, err)
	}
	var in struct {
		ID string `json:"request_id"` //nolint:tagliatelle // Existing device protocol.
	}
	if !readAgentJSON(c, &in) || !canonicalActionID(in.ID) {
		return agentJSON(c, 422, "invalid_request")
	}
	r, err := h.store.status(c.Context(), g.actor, in.ID)
	if err != nil {
		return actionFailure(c, err)
	}
	return h.sendResult(c, g, r)
}

func (h *actionHandler) liveRequest(
	ctx context.Context, actor host.Actor, browser string, r actionRequest,
) (actionRequest, error) {
	if r.State != actionPending {
		return r, nil
	}
	if g, ok := h.bound(r.BindingID); ok {
		if g.browser != browser || g.actor != actor {
			return actionRequest{}, errActionNotFound
		}
		err := h.checkGrant(ctx, g)
		if err == nil {
			return r, nil
		}
		if !errors.Is(err, host.ErrReadSessionDenied) && !errors.Is(err, host.ErrReadSessionEnded) {
			return actionRequest{}, err
		}
	}
	// A confirmation may have committed after status read the row. Reconcile
	// under its lock before declaring an orphaned binding expired.
	return h.store.expire(ctx, actor, r.RequestID)
}

func (h *actionHandler) sendResult(c fiber.Ctx, g actionGrant, r actionRequest) error {
	r, err := h.liveRequest(c.Context(), g.actor, g.browser, r)
	if err != nil {
		return actionFailure(c, err)
	}
	out, err := h.wireResult(r)
	if err != nil {
		return actionFailure(c, err)
	}
	return c.JSON(out)
}

func (h *actionHandler) wireResult(r actionRequest) (fiber.Map, error) {
	out := fiber.Map{fieldRequestID: r.RequestID, fieldStatus: r.State}
	if r.State == actionPending {
		out[fieldReviewURL] = h.origin.String() + h.action.Path + "/requests/" + r.RequestID
		out[fieldExpiresAt] = r.ExpiresAt
	}
	fields, err := h.resultFields(r)
	if err != nil {
		return nil, err
	}
	if r.State == actionSucceeded {
		version := h.action.Version
		if _, declared := h.action.PreviousResultFields[r.Version]; declared {
			version = r.Version
		}
		out[receiptSchemaKey] = version
	}
	for key, value := range fields {
		out[key] = value
	}
	return out, nil
}

func (h *actionHandler) resultFields(r actionRequest) (map[string]string, error) {
	if r.State != actionSucceeded {
		return map[string]string{}, nil
	}
	fields, ok := h.action.PreviousResultFields[r.Version]
	if !ok {
		fields = h.action.ResultFields
	}
	if err := validateActionResult(fields, r.Result); err != nil {
		return nil, errActionUnknown
	}
	return r.Result, nil
}

func actionFailure(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, errActionExpired), errors.Is(err, host.ErrReadSessionEnded):
		return agentJSON(c, 401, problemAuthorizationRequired)
	case errors.Is(err, errActionUnauthorized), errors.Is(err, host.ErrReadSessionDenied), errors.Is(err, crud.ErrDenied):
		return agentJSON(c, 403, problemDenied)
	case errors.Is(err, errActionInvalid), errors.Is(err, crud.ErrInvalidQuery):
		return agentJSON(c, 422, "invalid_request")
	case errors.Is(err, errActionNotFound), errors.Is(err, crud.ErrNotFound):
		return agentJSON(c, 404, problemNotFound)
	case errors.Is(err, errActionConflict), errors.Is(err, crud.ErrConflict):
		return agentJSON(c, 409, "conflict")
	case errors.Is(err, errActionUnknown):
		return agentJSON(c, 503, problemOutcomeUnknown)
	default:
		return agentJSON(c, 503, problemUnavailable)
	}
}
