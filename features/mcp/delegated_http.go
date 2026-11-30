package mcp

import (
	"context"
	"encoding/json"

	"github.com/gofiber/fiber/v3"

	"github.com/assurrussa/goadmin/host"
)

func (h *actionHandler) delegatedAdmission(g actionGrant) admitOperation {
	return func(ctx context.Context) error {
		ready, release := h.fences.acquire(g.browser)
		defer release()
		if !ready {
			return errActionTransition
		}
		deadline, err := h.sessionDeadline(ctx, g.session)
		if err != nil {
			return err
		}
		if !h.grants.now().Before(deadline) || !h.currentDelegatedBearer(g) {
			return host.ErrReadSessionEnded
		}
		return nil
	}
}

func (h *actionHandler) currentDelegatedBearer(g actionGrant) bool {
	op := h.catalog.entries[h.action.Path].operation
	return h.catalog.shift.admitsBearer(h.action.Path, g, op)
}

func (h *actionHandler) executeDelegated(c fiber.Ctx) error {
	g, err := h.bearer(c)
	if err != nil {
		return actionFailure(c, err)
	}
	var input map[string]json.RawMessage
	var id string
	if !readAgentJSON(c, &input) || json.Unmarshal(input[fieldRequestID], &id) != nil {
		return actionFailure(c, errActionInvalid)
	}
	delete(input, fieldRequestID)
	s := delegatedStore{actionStore: h.store, op: h.delegated}
	r, err := s.execute(c.Context(), g.actor, id, input, h.delegatedAdmission(g))
	if err != nil {
		return actionFailure(c, err)
	}
	return h.sendResult(c, g, r)
}

func (h *actionHandler) lookupDelegated(c fiber.Ctx) error {
	g, err := h.bearer(c)
	if err != nil {
		return actionFailure(c, err)
	}
	var input struct {
		ID string `json:"request_id"` //nolint:tagliatelle // Existing device protocol.
	}
	if !readAgentJSON(c, &input) {
		return actionFailure(c, errActionInvalid)
	}
	s := delegatedStore{actionStore: h.store, op: h.delegated}
	r, err := s.lookup(c.Context(), g.actor, input.ID, h.delegatedAdmission(g))
	if err != nil {
		return actionFailure(c, err)
	}
	return h.sendResult(c, g, r)
}
