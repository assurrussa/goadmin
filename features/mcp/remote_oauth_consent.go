package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ory/fosite"

	"github.com/assurrussa/goadmin/host"
)

type remoteConsentEntry struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Group       string          `json:"group"`
	Policy      OperationPolicy `json:"policy"`
	Version     string          `json:"version"`
	Scope       string          `json:"scope"`
	Tools       []catalogTool   `json:"tools,omitempty"`
	snapshot    remoteGrantOperation
}

type remoteConsentDecision struct {
	Intent     string   `json:"intent"`
	Operations []string `json:"operations"`
	Offline    bool     `json:"offline"`
	Decline    bool     `json:"decline"`
}

func remoteAuthorizationValues(raw, resource string) (url.Values, error) {
	if len(raw) > remoteOAuthBodyLimit {
		return nil, fosite.ErrInvalidRequest
	}
	values, err := url.ParseQuery(raw)
	if err != nil || !slices.Equal(values["resource"], []string{resource}) || values.Has("audience") {
		return nil, fosite.ErrInvalidRequest
	}
	for _, key := range []string{"client_id", "redirect_uri", "response_type", "state", "code_challenge", "code_challenge_method"} {
		if len(values[key]) != 1 || values.Get(key) == "" {
			return nil, fosite.ErrInvalidRequest
		}
	}
	if values.Get("code_challenge_method") != "S256" || values.Get("response_type") != fieldCode ||
		len(values["scope"]) > 1 || !remoteClientID.MatchString(values.Get("client_id")) {
		return nil, fosite.ErrInvalidRequest
	}
	if values.Get("scope") == "" {
		values.Set("scope", remoteScopeRead+" "+remoteScopeWrite)
	}
	return values, nil
}

func (h *remoteHandler) consentEntries(ctx context.Context, actor host.Actor, scopes []string) ([]remoteConsentEntry, error) {
	result := make([]remoteConsentEntry, 0)
	err := h.grants.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		for _, entry := range h.catalog.entries {
			scope := remoteOperationScope(entry.operation.Policy)
			if scope == "" || !slices.Contains(scopes, scope) {
				continue
			}
			if err := h.checkRemoteOperation(ctx, tx, actor, entry); errors.Is(err, errRemoteGrantUnavailable) {
				continue
			} else if err != nil {
				return err
			}
			snapshot, err := remoteOperationFor(entry)
			if err != nil {
				return err
			}
			result = append(result, remoteConsentEntry{
				ID: entry.operation.ID, Title: entry.title, Description: entry.description,
				Group: entry.operation.Group, Policy: entry.operation.Policy, Version: entry.operation.Version,
				Scope: entry.operation.Scope, Tools: entry.tools, snapshot: snapshot,
			})
		}
		return nil
	})
	slices.SortFunc(result, func(a, b remoteConsentEntry) int {
		if a.Group != b.Group {
			return strings.Compare(a.Group, b.Group)
		}
		return strings.Compare(a.ID, b.ID)
	})
	return result, err
}

func remoteConsentFingerprint(query string, entries []remoteConsentEntry) [32]byte {
	// Each current catalogue digest is fixed-size, and consentEntries sorts them.
	// Bind what the browser reviewed even if the process or catalogue changes.
	body := make([]byte, 0, len(query)+1+len(entries)*sha256.Size)
	body = append(body, query...)
	body = append(body, 0)
	for _, entry := range entries {
		body = append(body, entry.snapshot.Fingerprint[:]...)
	}
	return sha256.Sum256(body)
}

func (h *remoteHandler) authorize(c fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Referrer-Policy", "no-referrer")
	c.Set("X-Frame-Options", "DENY")
	c.Response().Header.Add("Content-Security-Policy", "frame-ancestors 'none'")
	actor, ok := h.app.CurrentActor(c)
	login, err := h.app.CurrentLocalAuth(c)
	if !ok || err != nil || login.SubjectID.String() != actor.SubjectID || login.SessionID == "" {
		return c.SendStatus(http.StatusUnauthorized)
	}
	values, err := remoteAuthorizationValues(string(c.Request().URI().QueryString()), h.resource)
	if err != nil {
		return c.SendStatus(http.StatusBadRequest)
	}
	query := values.Encode()
	values.Set("audience", h.resource)
	request := &http.Request{
		Method: c.Method(), URL: &url.URL{Path: remoteAuthorizePath, RawQuery: values.Encode()},
		Header: make(http.Header), Body: http.NoBody,
	}
	var authorization fosite.AuthorizeRequester
	err = h.store.RunInTx(c.Context(), func(ctx context.Context) error {
		client, clientErr := h.store.GetClient(ctx, values.Get("client_id"))
		if clientErr != nil {
			return clientErr
		}
		if client == nil || !slices.Contains(client.GetRedirectURIs(), values.Get("redirect_uri")) {
			// Never normalize a registered callback into an attacker-controlled one.
			return fosite.ErrInvalidClient
		}
		var authErr error
		authorization, authErr = h.provider.NewAuthorizeRequest(ctx, request.WithContext(ctx))
		return authErr
	})
	if err != nil {
		if authorization == nil {
			if errors.Is(err, fosite.ErrNotFound) || errors.Is(err, fosite.ErrInvalidClient) {
				return remoteOAuthError(c, http.StatusBadRequest, "invalid_client")
			}
			return c.SendStatus(http.StatusServiceUnavailable)
		}
		if c.Method() == http.MethodPost {
			return c.SendStatus(http.StatusBadRequest)
		}
		response := httptest.NewRecorder()
		h.provider.WriteAuthorizeError(c.Context(), response, authorization, err)
		return remoteOAuthResponse(c, response)
	}
	if c.Method() == http.MethodPost {
		return h.decideRemoteConsent(c, authorization, actor, login.SessionID, query)
	}
	entries, err := h.consentEntries(c.Context(), actor, authorization.GetRequestedScopes())
	if err != nil {
		return c.SendStatus(http.StatusServiceUnavailable)
	}
	intent, err := h.grants.startConsent(c.Context(), actor, login.SessionID, remoteConsentFingerprint(query, entries))
	if err != nil {
		return c.SendStatus(http.StatusServiceUnavailable)
	}
	return h.app.Render(c, "agent/RemoteConsent", map[string]any{
		"intent": intent.String(), "submitURL": remoteAuthorizePath + "?" + query,
		"clientID": authorization.GetClient().GetID(), "operations": entries,
		"offlineAvailable": slices.Contains(authorization.GetRequestedScopes(), remoteScopeOffline),
	})
}

func (h *remoteHandler) decideRemoteConsent(c fiber.Ctx, authorization fosite.AuthorizeRequester,
	actor host.Actor, sessionID, query string,
) error {
	var decision remoteConsentDecision
	if len(c.Body()) > remoteOAuthBodyLimit || json.Unmarshal(c.Body(), &decision) != nil {
		return c.SendStatus(http.StatusBadRequest)
	}
	intent, err := uuid.Parse(decision.Intent)
	if err != nil {
		return c.SendStatus(http.StatusBadRequest)
	}
	var granted fosite.AuthorizeResponder
	err = h.store.RunInTx(c.Context(), func(ctx context.Context) error {
		var decisionErr error
		granted, decisionErr = h.commitRemoteConsent(ctx, authorization, actor, sessionID, query, intent, decision)
		return decisionErr
	})
	if errors.Is(err, errRemoteGrantUnavailable) {
		return c.SendStatus(http.StatusForbidden)
	}
	if errors.Is(err, errRemoteGrantInvalid) {
		return c.SendStatus(http.StatusBadRequest)
	}
	if err != nil {
		return c.SendStatus(http.StatusServiceUnavailable)
	}
	response := httptest.NewRecorder()
	if decision.Decline {
		h.provider.WriteAuthorizeError(c.Context(), response, authorization, fosite.ErrAccessDenied)
	} else {
		h.provider.WriteAuthorizeResponse(c.Context(), response, authorization, granted)
	}
	target := response.Header().Get("Location")
	if target == "" {
		return c.SendStatus(http.StatusServiceUnavailable)
	}
	return c.JSON(fiber.Map{"redirect": target})
}

func (h *remoteHandler) commitRemoteConsent(
	ctx context.Context, authorization fosite.AuthorizeRequester, actor host.Actor,
	sessionID, query string, intent uuid.UUID, decision remoteConsentDecision,
) (fosite.AuthorizeResponder, error) {
	clientID := authorization.GetClient().GetID()
	client, err := h.store.GetClient(ctx, clientID)
	if errors.Is(err, fosite.ErrNotFound) {
		return nil, errRemoteGrantUnavailable
	}
	if err != nil {
		return nil, err
	}
	if client == nil || !slices.Contains(client.GetRedirectURIs(), authorization.GetRedirectURI().String()) {
		return nil, errRemoteGrantUnavailable
	}
	if err := h.lockConsentLogin(ctx, actor, sessionID); err != nil {
		return nil, err
	}
	entries, err := h.consentEntries(ctx, actor, authorization.GetRequestedScopes())
	if err != nil {
		return nil, err
	}
	fingerprint := remoteConsentFingerprint(query, entries)
	if err := h.grants.consumeConsent(ctx, intent, actor, sessionID, fingerprint); err != nil || decision.Decline {
		return nil, err
	}
	if err := h.lockConsentLogin(ctx, actor, sessionID); err != nil {
		return nil, err
	}
	operations, err := h.approvedRemoteOperations(ctx, authorization, actor, decision.Operations)
	if err != nil {
		return nil, err
	}
	grant, err := h.grants.approve(ctx, h.binding(clientID), actor, operations, remoteConsentLifetime)
	if err != nil {
		return nil, err
	}
	authorization.SetID(grant.ID.String())
	authorization.GrantAudience(h.resource)
	for _, operation := range operations {
		authorization.GrantScope(remoteOperationScope(operation.Policy))
	}
	if decision.Offline && slices.Contains(authorization.GetRequestedScopes(), remoteScopeOffline) {
		authorization.GrantScope(remoteScopeOffline)
	}
	return h.provider.NewAuthorizeResponse(ctx, authorization, &fosite.DefaultSession{Subject: actor.SubjectID})
}

func (h *remoteHandler) lockConsentLogin(ctx context.Context, actor host.Actor, sessionID string) error {
	return h.grants.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		const canonical = `SELECT l.expires_at FROM auth_subjects s
			JOIN administrations a ON a.subject_id=s.id JOIN auth_sessions l ON l.subject_id=s.id
			WHERE s.id=$1 AND a.id=$2 AND a.deleted_at IS NULL AND s.status='active' AND s.retired_at IS NULL
			AND l.id=$3 AND l.realm='admin' AND l.scope='authenticated' AND l.revoked_at IS NULL
			AND l.security_version=s.security_version FOR SHARE OF s,a,l`
		var expires time.Time
		err := tx.QueryRow(ctx, canonical, actor.SubjectID, actor.AdminID, sessionID).Scan(&expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return errRemoteGrantUnavailable
		}
		if err != nil {
			return err
		}
		now, err := actionClock(ctx, tx)
		if err != nil {
			return err
		}
		if !now.Before(expires) {
			return errRemoteGrantUnavailable
		}
		return nil
	})
}

func (h *remoteHandler) approvedRemoteOperations(ctx context.Context, authorization fosite.AuthorizeRequester,
	actor host.Actor, selected []string,
) ([]remoteGrantOperation, error) {
	if len(selected) == 0 || len(selected) > remoteGrantMaxOperations {
		return nil, errRemoteGrantInvalid
	}
	operations := make([]remoteGrantOperation, 0, len(selected))
	err := h.grants.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
		for _, entry := range h.catalog.entries {
			if !slices.Contains(selected, entry.operation.ID) {
				continue
			}
			if !slices.Contains(authorization.GetRequestedScopes(), remoteOperationScope(entry.operation.Policy)) {
				return errRemoteGrantUnavailable
			}
			if err := h.checkRemoteOperation(ctx, tx, actor, entry); err != nil {
				return err
			}
			operation, err := remoteOperationFor(entry)
			if err != nil {
				return err
			}
			operations = append(operations, operation)
		}
		if len(operations) != len(selected) {
			return errRemoteGrantUnavailable
		}
		return nil
	})
	return operations, err
}
