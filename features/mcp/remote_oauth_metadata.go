package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/ory/fosite"

	"github.com/assurrussa/goadmin/features/mcp/internal/remoteoauth"
)

const remoteOAuthBodyLimit = 8192

func (h *remoteHandler) resourceMetadata(c fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"resource": h.resource, "authorization_servers": []string{h.issuer},
		"scopes_supported": remoteScopes, "bearer_methods_supported": []string{"header"},
	})
}

func (h *remoteHandler) issuerMetadata(c fiber.Ctx) error {
	metadata := fiber.Map{
		"issuer": h.issuer, "authorization_endpoint": h.origin + remoteAuthorizePath,
		"token_endpoint": h.origin + remoteTokenPath, "revocation_endpoint": h.origin + remoteRevocationPath,
		"response_types_supported": []string{fieldCode}, "grant_types_supported": remoteGrants,
		"scopes_supported": remoteScopes, "code_challenge_methods_supported": []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{remoteClientAuthNone},
	}
	if h.dcr {
		metadata["registration_endpoint"] = h.origin + remoteRegistration
	}
	return c.JSON(metadata)
}

//nolint:tagliatelle // OAuth DCR uses these fixed RFC 7591 field names.
type remoteRegistrationRequest struct {
	RedirectURIs  []string `json:"redirect_uris"`
	AuthMethod    string   `json:"token_endpoint_auth_method"`
	GrantTypes    []string `json:"grant_types"`
	ResponseTypes []string `json:"response_types"`
}

func (r remoteRegistrationRequest) valid() bool {
	return len(r.RedirectURIs) == 1 && chatGPTCallback.MatchString(r.RedirectURIs[0]) &&
		(r.AuthMethod == "" || r.AuthMethod == remoteClientAuthNone) &&
		!slices.ContainsFunc(r.GrantTypes, func(value string) bool { return !slices.Contains(remoteGrants, value) }) &&
		!slices.ContainsFunc(r.ResponseTypes, func(value string) bool { return value != fieldCode })
}

func (h *remoteHandler) registerClient(c fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	var input remoteRegistrationRequest
	if len(c.Body()) > remoteOAuthBodyLimit || json.Unmarshal(c.Body(), &input) != nil || !input.valid() {
		return remoteOAuthError(c, http.StatusBadRequest, "invalid_client_metadata")
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return remoteOAuthError(c, http.StatusServiceUnavailable, "temporarily_unavailable")
	}
	client := remotePublicClient(h.resource, hex.EncodeToString(random[:]), input.RedirectURIs[0])
	var registered *fosite.DefaultClient
	err := h.store.RunInTx(c.Context(), func(ctx context.Context) error {
		var registrationErr error
		registered, registrationErr = h.store.RegisterClient(ctx, client)
		return registrationErr
	})
	if errors.Is(err, remoteoauth.ErrRegistrationCapacity) {
		return remoteOAuthError(c, http.StatusTooManyRequests, "temporarily_unavailable")
	}
	if err != nil || registered == nil {
		return remoteOAuthError(c, http.StatusServiceUnavailable, "temporarily_unavailable")
	}
	return c.Status(http.StatusCreated).JSON(fiber.Map{
		"client_id": registered.ID, "redirect_uris": registered.RedirectURIs,
		"token_endpoint_auth_method": remoteClientAuthNone, "grant_types": registered.GrantTypes,
		"response_types": registered.ResponseTypes, "scope": strings.Join(registered.Scopes, " "),
	})
}

func remoteOAuthError(c fiber.Ctx, status int, code string) error {
	c.Set("Cache-Control", "no-store")
	return c.Status(status).JSON(fiber.Map{"error": code})
}
