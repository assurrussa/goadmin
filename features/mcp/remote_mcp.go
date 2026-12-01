package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/jackc/pgx/v5"
	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ory/fosite"

	"github.com/assurrussa/goadmin/host"
	integrationroles "github.com/assurrussa/goadmin/internal/auth"
)

const remoteMCPBodyLimit = 64 * 1024

func remoteOperationScope(policy OperationPolicy) string {
	switch policy {
	case PolicyRead:
		return remoteScopeRead
	case PolicyDelegated, PolicyConfirmed:
		return remoteScopeWrite
	default:
		return ""
	}
}

func remoteOperationFor(entry *catalogEntry) (remoteGrantOperation, error) {
	// Include the canonical operation descriptor, authorization keys, and tool
	// names. A changed transport policy cannot inherit an older approval.
	definition := struct {
		Operation   OperationDescriptor `json:"operation"`
		Permissions []string            `json:"permissions"`
		Tools       []catalogTool       `json:"tools"`
		RemoteOnly  bool                `json:"remoteOnly,omitempty"`
	}{entry.operation, entry.permissions, entry.tools, entry.remoteOnly}
	body, err := json.Marshal(definition)
	if err != nil {
		return remoteGrantOperation{}, err
	}
	return remoteGrantOperation{
		ID: entry.operation.ID, Version: entry.operation.Version, Policy: entry.operation.Policy,
		Fingerprint: sha256.Sum256(body),
	}, nil
}

func (h *remoteHandler) checkRemoteOperation(ctx context.Context, tx pgx.Tx, actor host.Actor, entry *catalogEntry) error {
	if remoteOperationScope(entry.operation.Policy) == "" || entry.handler == nil || len(entry.permissions) == 0 {
		return errRemoteGrantUnavailable
	}
	ctx = integrationroles.WithCanonicalAuthorization(ctx)
	if entry.operation.Policy == PolicyRead {
		if _, ok := entry.handler.(*resourceHandler); !ok {
			return errRemoteGrantUnavailable
		}
		const superRoleQuery = `SELECT 1 FROM auth_subject_roles sr
			JOIN auth_roles r ON r.id=sr.role_id WHERE sr.subject_id=$1 AND lower(r.slug)=$2
			ORDER BY sr.role_id LIMIT 1 FOR SHARE OF sr,r`
		if !integrationroles.RolePreviewAllows(ctx, integrationroles.ParsePermissionKey(entry.permissions[0])) {
			return errRemoteGrantUnavailable
		}
		var present int
		err := tx.QueryRow(ctx, superRoleQuery, actor.SubjectID, integrationroles.SuperAdminRole).Scan(&present)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	// Match the native mutation's canonical permission controls. These shared
	// locks are held until the authorized command or receipt transaction ends.
	const allowed = `SELECT 1 FROM auth_subject_roles sr
		JOIN auth_role_permissions rp ON rp.role_id=sr.role_id JOIN auth_permissions p ON p.id=rp.permission_id
		WHERE sr.subject_id=$1 AND p.permission_key=$2 ORDER BY sr.role_id LIMIT 1 FOR SHARE OF sr,rp,p`
	for _, permission := range entry.permissions {
		if !integrationroles.RolePreviewAllows(ctx, integrationroles.ParsePermissionKey(permission)) {
			return errRemoteGrantUnavailable
		}
		var present int
		if err := tx.QueryRow(ctx, allowed, actor.SubjectID, permission).Scan(&present); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errRemoteGrantUnavailable
			}
			return err
		}
	}
	return nil
}

type remoteBearerProof struct {
	expires time.Time
	verify  func(context.Context) error
}

func (h *remoteHandler) remoteAdmission(
	grant remoteGrant, entry *catalogEntry, operation remoteGrantOperation, proof remoteBearerProof,
) admitOperation {
	return func(ctx context.Context) error {
		err := h.grants.run(ctx, func(ctx context.Context, tx pgx.Tx) error {
			if proof.verify != nil {
				if err := proof.verify(ctx); err != nil {
					return err
				}
			}
			if err := h.grants.admit(ctx, grant.ID, grant.Binding, grant.Actor, operation); err != nil {
				return err
			}
			if err := h.checkRemoteOperation(ctx, tx, grant.Actor, entry); err != nil {
				return err
			}
			if !proof.expires.IsZero() && !time.Now().Before(proof.expires) {
				return errRemoteGrantUnavailable
			}
			// Sample grant time after any wait on canonical permission rows.
			return h.grants.admit(ctx, grant.ID, grant.Binding, grant.Actor, operation)
		})
		if errors.Is(err, errRemoteGrantUnavailable) {
			return errors.Join(host.ErrReadSessionDenied, err)
		}
		return err
	}
}

type remoteToolGroup struct {
	entry *catalogEntry
	admit admitOperation
}

func (h *remoteHandler) eligibleRemoteOperations(
	ctx context.Context, grant remoteGrant, scopes []string, proof remoteBearerProof,
) ([]remoteToolGroup, error) {
	var result []remoteToolGroup
	for _, entry := range h.catalog.entries {
		scope := remoteOperationScope(entry.operation.Policy)
		if scope == "" || !slices.Contains(scopes, scope) {
			continue
		}
		current, err := remoteOperationFor(entry)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(grant.Operations, current) {
			continue
		}
		// The boundary already verified the access token. Per-tool invocation
		// checks it again before acquiring grant and permission locks.
		initial := h.remoteAdmission(grant, entry, current, remoteBearerProof{expires: proof.expires})
		if err := initial(ctx); errors.Is(err, errRemoteGrantUnavailable) {
			continue
		} else if err != nil {
			return nil, err
		}
		result = append(result, remoteToolGroup{entry: entry, admit: h.remoteAdmission(grant, entry, current, proof)})
	}
	return result, nil
}

func (h *remoteHandler) verifyRemoteBearer(ctx context.Context, token string, _ *http.Request) (*mcpauth.TokenInfo, error) {
	var info *mcpauth.TokenInfo
	err := h.store.RunInTx(ctx, func(ctx context.Context) error {
		kind, requester, err := h.provider.IntrospectToken(ctx, token, fosite.AccessToken, &fosite.DefaultSession{})
		if err != nil || kind != fosite.AccessToken || requester == nil ||
			!slices.Equal(requester.GetGrantedAudience(), []string{h.resource}) {
			return mcpauth.ErrInvalidToken
		}
		grant, err := h.grantFor(ctx, requester)
		if err != nil {
			return err
		}
		info = &mcpauth.TokenInfo{
			UserID: grant.ID.String(), Scopes: requester.GetGrantedScopes(),
			Expiration: requester.GetSession().GetExpiresAt(fosite.AccessToken),
			Extra:      map[string]any{"goadmin_remote_grant": grant},
		}
		return nil
	})
	if errors.Is(err, errRemoteGrantUnavailable) || errors.Is(err, mcpauth.ErrInvalidToken) {
		return nil, mcpauth.ErrInvalidToken
	}
	if err != nil {
		return nil, errors.New("mcp: remote authorization unavailable")
	}
	return info, nil
}

func (h *remoteHandler) serveAuthenticatedMCP(w http.ResponseWriter, r *http.Request) {
	info := mcpauth.TokenInfoFromContext(r.Context())
	if info == nil {
		http.Error(w, "Remote MCP authorization unavailable", http.StatusServiceUnavailable)
		return
	}
	grant, ok := info.Extra["goadmin_remote_grant"].(remoteGrant)
	authorization := strings.Fields(r.Header.Get("Authorization"))
	if !ok || len(authorization) != 2 {
		http.Error(w, "Remote MCP authorization unavailable", http.StatusServiceUnavailable)
		return
	}
	proof := remoteBearerProof{expires: info.Expiration, verify: func(ctx context.Context) error {
		current, err := h.verifyRemoteBearer(ctx, authorization[1], r)
		if errors.Is(err, mcpauth.ErrInvalidToken) || (err == nil && current.UserID != info.UserID) {
			return errRemoteGrantUnavailable
		}
		return err
	}}
	groups, err := h.eligibleRemoteOperations(r.Context(), grant, info.Scopes, proof)
	if err != nil {
		http.Error(w, "Remote MCP authorization unavailable", http.StatusServiceUnavailable)
		return
	}
	server := sdk.NewServer(&sdk.Implementation{Name: "goadmin", Version: "0.35.0"}, nil)
	for _, group := range groups {
		var err error
		if group.entry.operation.Policy == PolicyConfirmed {
			err = addRemoteConfirmedTools(server, group.entry, grant, group.admit)
		} else {
			err = addRemoteOperationTools(server, group.entry, grant.Actor, group.admit, grant.ID.String())
		}
		if err != nil {
			http.Error(w, "Remote MCP operations unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: remoteMCPBodyLimit,
	})
	handler.ServeHTTP(w, r)
}

func (h *remoteHandler) serveMCP(c fiber.Ctx) error {
	if len(c.Body()) > remoteMCPBodyLimit {
		return c.SendStatus(http.StatusRequestEntityTooLarge)
	}
	r, err := adaptor.ConvertRequest(c, true)
	if err != nil {
		return c.SendStatus(http.StatusBadRequest)
	}
	if browserOrigin := r.Header.Get("Origin"); browserOrigin != "" && browserOrigin != h.origin {
		return c.SendStatus(http.StatusForbidden)
	}
	// The supported transport profile is stateless JSON. It needs no live SSE
	// stream crossing the buffered Fiber adapter.
	if r.Method == http.MethodGet {
		return c.SendStatus(http.StatusMethodNotAllowed)
	}
	response := httptest.NewRecorder()
	protected := mcpauth.RequireBearerToken(h.verifyRemoteBearer, &mcpauth.RequireBearerTokenOptions{
		ResourceMetadataURL: h.origin + remoteMetadataPath,
	})(http.HandlerFunc(h.serveAuthenticatedMCP))
	protected.ServeHTTP(response, r.WithContext(c.Context()))
	return remoteOAuthResponse(c, response)
}
