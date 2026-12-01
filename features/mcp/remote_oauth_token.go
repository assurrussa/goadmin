package mcp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/google/uuid"
	"github.com/ory/fosite"

	"github.com/assurrussa/goadmin/features/mcp/internal/remoteoauth"
)

func remoteFormRequest(c fiber.Ctx) (*http.Request, error) {
	if len(c.Body()) > remoteOAuthBodyLimit || len(c.Request().URI().QueryString()) != 0 {
		return nil, fosite.ErrInvalidRequest
	}
	request, err := adaptor.ConvertRequest(c, true)
	if err != nil {
		return nil, fosite.ErrInvalidRequest
	}
	if err := request.ParseForm(); err != nil {
		return nil, fosite.ErrInvalidRequest
	}
	return request.WithContext(c.Context()), nil
}

func remoteOAuthResponse(c fiber.Ctx, response *httptest.ResponseRecorder) error {
	header := response.Header()
	for key, values := range header {
		if key == fiber.HeaderContentType {
			// Replace Fiber's default media type with Fosite's response type.
			c.Set(key, header.Get(key))
			continue
		}
		for _, value := range values {
			c.Append(key, value)
		}
	}
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	return c.Status(response.Code).Send(response.Body.Bytes())
}

func (h *remoteHandler) binding(clientID string) remoteGrantBinding {
	return remoteGrantBinding{Issuer: h.issuer, Resource: h.resource, ClientID: clientID}
}

func (h *remoteHandler) grantFor(ctx context.Context, requester fosite.Requester) (remoteGrant, error) {
	if requester == nil || requester.GetClient() == nil || requester.GetSession() == nil {
		return remoteGrant{}, errRemoteGrantUnavailable
	}
	id, err := uuid.Parse(requester.GetID())
	if err != nil {
		return remoteGrant{}, errRemoteGrantUnavailable
	}
	grant, err := h.grants.lookup(ctx, id, h.binding(requester.GetClient().GetID()))
	if err != nil {
		return remoteGrant{}, err
	}
	if requester.GetSession().GetSubject() != grant.Actor.SubjectID {
		return remoteGrant{}, errRemoteGrantUnavailable
	}
	return grant, nil
}

func (h *remoteHandler) tokenProof(request *http.Request) (clientID, credential, denial string) {
	values := request.PostForm
	clientID, grantType := values.Get("client_id"), values.Get("grant_type")
	if !remoteClientID.MatchString(clientID) || len(values["client_id"]) != 1 || len(values["grant_type"]) != 1 ||
		request.Header.Get("Authorization") != "" || values.Has("client_secret") {
		return "", "", "invalid_client"
	}
	if !slices.Equal(values["resource"], []string{h.resource}) || values.Has("audience") {
		return "", "", "invalid_target"
	}
	parameter := fieldCode
	switch grantType {
	case remoteCodeGrant:
		if len(values["redirect_uri"]) != 1 || len(values["code_verifier"]) != 1 || values.Has("scope") {
			return "", "", "invalid_grant"
		}
	case remoteRefreshGrant:
		if len(values["scope"]) > 1 {
			return "", "", "invalid_scope"
		}
		parameter = remoteRefreshGrant
	default:
		return "", "", "unsupported_grant_type"
	}
	if len(values[parameter]) != 1 || values.Get(parameter) == "" {
		return "", "", "invalid_grant"
	}
	return clientID, values.Get(parameter), ""
}

func (h *remoteHandler) revokeRemoteFamily(ctx context.Context, family, clientID string) error {
	id, err := uuid.Parse(family)
	if err != nil {
		return fosite.ErrServerError
	}
	return h.grants.revokeBound(ctx, id, h.binding(clientID))
}

func (h *remoteHandler) token(c fiber.Ctx) error {
	request, err := remoteFormRequest(c)
	if err != nil {
		return remoteOAuthError(c, http.StatusBadRequest, "invalid_request")
	}
	clientID, credential, invalid := h.tokenProof(request)
	if invalid != "" {
		return remoteOAuthError(c, http.StatusBadRequest, invalid)
	}
	var access fosite.AccessRequester
	var result fosite.AccessResponder
	var denial error
	err = h.store.RunInTx(request.Context(), func(ctx context.Context) error {
		ctx = remoteoauth.WithCredential(ctx, clientID, credential, h.strategy)
		var protocolErr error
		access, protocolErr = h.provider.NewAccessRequest(ctx, request.WithContext(ctx), &fosite.DefaultSession{})
		if protocolErr != nil {
			family, replay := remoteoauth.ReplayRevoked(ctx)
			if !replay {
				return protocolErr
			}
			// Commit the verified replay's revocation and return a protocol denial.
			denial = protocolErr
			return h.revokeRemoteFamily(ctx, family, clientID)
		}
		grant, grantErr := h.grantFor(ctx, access)
		if errors.Is(grantErr, errRemoteGrantUnavailable) {
			return fosite.ErrInvalidGrant
		}
		if grantErr != nil {
			return grantErr
		}
		if request.PostForm.Has("scope") && !sameRemoteScopes(request.PostForm.Get("scope"), access.GetGrantedScopes()) {
			return fosite.ErrInvalidScope
		}
		operations, operationErr := h.eligibleRemoteOperations(ctx, grant, access.GetRequestedScopes(), remoteBearerProof{})
		if operationErr != nil {
			return operationErr
		}
		if len(operations) == 0 {
			return fosite.ErrInvalidGrant
		}
		result, protocolErr = h.provider.NewAccessResponse(ctx, access)
		return protocolErr
	})
	response := httptest.NewRecorder()
	switch {
	case err != nil:
		h.provider.WriteAccessError(request.Context(), response, access, err)
	case denial != nil:
		h.provider.WriteAccessError(request.Context(), response, access, denial)
	default:
		h.provider.WriteAccessResponse(request.Context(), response, access, result)
	}
	return remoteOAuthResponse(c, response)
}

func sameRemoteScopes(requested string, granted fosite.Arguments) bool {
	actual, expected := strings.Fields(requested), slices.Clone(granted)
	slices.Sort(actual)
	slices.Sort(expected)
	return slices.Equal(actual, expected)
}

func (h *remoteHandler) revokeToken(c fiber.Ctx) error {
	request, err := remoteFormRequest(c)
	if err != nil {
		return remoteOAuthError(c, http.StatusBadRequest, "invalid_request")
	}
	values := request.PostForm
	clientID, presented := values.Get("client_id"), values.Get("token")
	if !remoteClientID.MatchString(clientID) || len(values["client_id"]) != 1 || len(values["token"]) != 1 || presented == "" ||
		request.Header.Get("Authorization") != "" || values.Has("client_secret") {
		return remoteOAuthError(c, http.StatusBadRequest, "invalid_request")
	}
	err = h.store.RunInTx(request.Context(), func(ctx context.Context) error {
		ctx = remoteoauth.WithCredential(ctx, clientID, presented, h.strategy)
		if err := h.provider.NewRevocationRequest(ctx, request.WithContext(ctx)); err != nil {
			return err
		}
		family, revoked := remoteoauth.RevokedRequest(ctx)
		if !revoked {
			return nil
		}
		return h.revokeRemoteFamily(ctx, family, clientID)
	})
	response := httptest.NewRecorder()
	h.provider.WriteRevocationResponse(request.Context(), response, err)
	return remoteOAuthResponse(c, response)
}
