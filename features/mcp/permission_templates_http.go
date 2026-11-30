package mcp

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/assurrussa/goadmin/internal/adminpreferences"
)

const catalogTemplates = catalogPath + "/templates"

func (h catalogHandler) templates(c fiber.Ctx) error {
	session, err := h.session(c)
	if err != nil {
		return err
	}
	if login := session.login(true); login.err != nil {
		return shiftBrowserAuthFailure(c, login.err)
	}
	available := make(map[string]OperationDescriptor)
	for _, entry := range h.catalog.entries {
		allowed, accessErr := entry.handler.available(session)
		if accessErr != nil && !catalogDenied(accessErr) {
			return agentJSON(c, http.StatusServiceUnavailable, problemUnavailable)
		}
		if allowed && accessErr == nil {
			available[entry.operation.ID] = entry.operation
		}
	}
	store := newPermissionTemplateStore(h.app.Unwrap().GridDB(), h.catalog.origin.String())
	var p permissionTemplates
	if c.Method() == http.MethodPost {
		var change templateChange
		if !readJSONObject(c, &change, shiftMaxRequest) {
			return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
		}
		p, err = store.change(c.Context(), session.actor, change, available)
	} else {
		p, err = store.load(c.Context(), session.actor)
	}
	switch {
	case errors.Is(err, errTemplateInput):
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	case errors.Is(err, errTemplateMissing):
		return agentJSON(c, http.StatusNotFound, problemNotFound)
	case errors.Is(err, adminpreferences.ErrConflict):
		return agentJSON(c, http.StatusConflict, "stale_version")
	case err != nil:
		return agentJSON(c, http.StatusServiceUnavailable, problemUnavailable)
	default:
		return c.JSON(p.view(available))
	}
}
