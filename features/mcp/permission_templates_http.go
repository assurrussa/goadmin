package mcp

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/assurrussa/goadmin/internal/adminpreferences"
)

const catalogTemplates = catalogPath + "/templates"

func requestTemplateTransport(c fiber.Ctx) (templateTransport, bool) {
	values := c.Request().URI().QueryArgs().PeekMulti("transport")
	if len(values) == 0 {
		return templateNative, true
	}
	if len(values) != 1 {
		return templateNative, false
	}
	switch string(values[0]) {
	case "native":
		return templateNative, true
	case "remote":
		return templateRemote, true
	default:
		return templateNative, false
	}
}

func (h catalogHandler) templates(c fiber.Ctx) error {
	session, err := h.session(c)
	if err != nil {
		return err
	}
	transport, valid := requestTemplateTransport(c)
	if !valid {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}
	if transport == templateRemote {
		return h.remoteTemplates(c, session)
	}
	return h.nativeTemplates(c, session)
}

func (h catalogHandler) nativeTemplates(c fiber.Ctx, session *catalogSession) error {
	if login := session.login(true); login.err != nil {
		return shiftBrowserAuthFailure(c, login.err)
	}
	available := make(map[string]OperationDescriptor)
	for _, entry := range h.catalog.entries {
		if entry.remoteOnly {
			continue
		}
		allowed, accessErr := entry.handler.available(session)
		if accessErr != nil && !catalogDenied(accessErr) {
			return agentJSON(c, http.StatusServiceUnavailable, problemUnavailable)
		}
		if allowed && accessErr == nil {
			available[entry.operation.ID] = entry.operation
		}
	}
	return h.serveTemplates(c, session, templateNative, available)
}

func (h catalogHandler) remoteTemplates(c fiber.Ctx, session *catalogSession) error {
	remote := h.catalog.remote
	if remote == nil {
		return agentJSON(c, http.StatusNotFound, problemNotFound)
	}
	login, err := h.app.CurrentLocalAuth(c)
	if err != nil || login.SubjectID.String() != session.actor.SubjectID || login.SessionID == "" {
		return agentJSON(c, http.StatusUnauthorized, problemDenied)
	}
	entries, err := remote.consentEntries(c.Context(), session.actor, []string{remoteScopeRead, remoteScopeWrite})
	if err != nil {
		return agentJSON(c, http.StatusServiceUnavailable, problemUnavailable)
	}
	available := make(map[string]OperationDescriptor, len(entries))
	for _, entry := range entries {
		available[entry.ID] = OperationDescriptor{
			ID: entry.ID, Policy: entry.Policy, Version: entry.Version, Scope: entry.Scope, Group: entry.Group,
		}
	}
	return h.serveTemplates(c, session, templateRemote, available)
}

func (h catalogHandler) serveTemplates(
	c fiber.Ctx, session *catalogSession, transport templateTransport, available map[string]OperationDescriptor,
) error {
	store := newPermissionTemplateStore(h.app.Unwrap().GridDB(), h.catalog.origin.String(), transport)
	var err error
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
