package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sync"
	"time"
)

var codePattern = regexp.MustCompile(`^[A-Z2-7]{5}-[A-Z2-7]{5}$`)

const (
	routePair                     = "pair"
	routeToken                    = "token"
	problemBrowserRefreshRequired = "browser_refresh_required"
)

type gateway struct {
	hideProtected func()
	connectTool   string
	origin        *url.URL
	path          string
	client        *http.Client
	shift         *shiftClient

	// Only pairing/exchange are serialized. Reads may proceed concurrently.
	mu         sync.Mutex
	pending    gatewayPairing
	token      string
	validUntil time.Time
}

type gatewayPairing struct {
	Code            string `json:"code"`
	DeviceSecret    string `json:"device_secret"`    //nolint:tagliatelle // Existing device protocol.
	VerificationURL string `json:"verification_url"` //nolint:tagliatelle // Existing device protocol.
	ExpiresIn       int    `json:"expires_in"`       //nolint:tagliatelle // Existing device protocol.
}

func newGateway(origin, path string) (*gateway, error) {
	u, err := adminOrigin(origin)
	if err != nil {
		return nil, err
	}
	if !pathPattern.MatchString(path) {
		return nil, errors.New("mcp: provide the configured resource path using -resource-path or GOADMIN_MCP_RESOURCE_PATH")
	}
	client := &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &gateway{origin: u, path: path, client: client}, nil
}

// post contacts only a route selected by the tool implementation. Neither the
// upstream response body nor an HTTP error gets reflected in a tool error.
func (g *gateway) post(ctx context.Context, route, token string, in, out any) (int, error) {
	return g.postPath(ctx, g.path+"/"+route, token, in, out, nil)
}

func (g *gateway) postPath(ctx context.Context, path, token string, in, out any, serverError *string) (int, error) {
	data, err := json.Marshal(in)
	if err != nil {
		return 0, err
	}
	// Origin and resource paths are validated operator configuration. The implementation selects every endpoint.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.origin.String()+path, bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	// The client refuses redirects and uses the configured origin.
	resp, err := g.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode == http.StatusConflict && serverError != nil) {
		var problem struct {
			Error string `json:"error"`
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1025))
		if err != nil || len(body) > 1024 || json.Unmarshal(body, &problem) != nil {
			return resp.StatusCode, errors.New("mcp: resource endpoint is unavailable")
		}
		// A missing proxy route is not evidence a record or receipt is missing.
		if resp.StatusCode == http.StatusNotFound && problem.Error != problemNotFound {
			return resp.StatusCode, errors.New("mcp: resource endpoint is unavailable")
		}
		if serverError != nil {
			*serverError = problem.Error
		}
	}
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated {
		const limit = 1 << 20
		body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil || len(body) > limit {
			return resp.StatusCode, errors.New("invalid response size")
		}
		return resp.StatusCode, json.Unmarshal(body, out)
	}
	return resp.StatusCode, nil
}

func gatewayUnavailable() *toolProblem {
	return &toolProblem{Error: problemUnavailable, Message: "The admin server could not complete the request."}
}

func (g *gateway) recoverProtectedTools(problem *toolProblem) *toolProblem {
	if g.hideProtected != nil {
		g.hideProtected()
		problem.connectTool = g.connectTool
	}
	return problem
}

func (g *gateway) read(ctx context.Context, route string, in, out any) *toolProblem {
	token, problem := g.credential(ctx)
	if problem != nil {
		return g.recoverProtectedTools(problem)
	}
	status, err := g.post(ctx, route, token, in, out)
	if err != nil {
		return gatewayUnavailable()
	}
	switch status {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized:
		return g.recoverProtectedTools(g.expiredCredential(ctx, token))
	case http.StatusConflict:
		return g.browserRefreshRequired()
	case http.StatusForbidden:
		return g.recoverProtectedTools(&toolProblem{Error: problemDenied, Message: "Access to the resource is denied."})
	case http.StatusNotFound:
		return &toolProblem{Error: problemNotFound, Message: "The record was not found."}
	case http.StatusUnprocessableEntity, http.StatusBadRequest:
		return &toolProblem{Error: problemInvalidInput, Message: "The admin server rejected the input."}
	default:
		return gatewayUnavailable()
	}
}

func (g *gateway) credential(ctx context.Context) (string, *toolProblem) {
	if g.shift != nil {
		return g.shift.credential(ctx, g)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !time.Now().Before(g.validUntil) && (g.token != "" || g.pending.DeviceSecret != "") {
		g.token, g.pending = "", gatewayPairing{}
		return "", g.startPairing(ctx, problemExpired)
	}
	if g.token != "" {
		return g.token, nil
	}
	if g.pending.DeviceSecret == "" {
		return "", g.startPairing(ctx, problemAuthorizationRequired)
	}

	var grant struct {
		Token     string `json:"access_token"` //nolint:tagliatelle // Existing device protocol.
		ExpiresIn int    `json:"expires_in"`   //nolint:tagliatelle // Existing device protocol.
	}
	status, err := g.post(ctx, routeToken, "", map[string]string{fieldDeviceSecret: g.pending.DeviceSecret}, &grant)
	if err != nil {
		return "", gatewayUnavailable()
	}
	switch status {
	case http.StatusAccepted:
		return "", g.pending.instructions("authorization_pending")
	case http.StatusOK:
		g.pending = gatewayPairing{}
		if grant.Token == "" || grant.ExpiresIn <= 0 || grant.ExpiresIn > int(grantLifetime.Seconds()) {
			return "", gatewayUnavailable()
		}
		g.token, g.validUntil = grant.Token, time.Now().Add(time.Duration(grant.ExpiresIn)*time.Second)
		return g.token, nil
	case http.StatusForbidden:
		g.pending = gatewayPairing{}
		return "", &toolProblem{Error: problemDenied, Message: "The operator denied this connection request."}
	case http.StatusGone:
		g.pending = gatewayPairing{}
		return "", g.startPairing(ctx, problemExpired)
	default:
		return "", gatewayUnavailable()
	}
}

// expiredCredential compares the rejected token under the same lock used for exchange.
// A late 401 cannot invalidate another call's pending pairing or replacement grant.
func (g *gateway) expiredCredential(ctx context.Context, rejected string) *toolProblem {
	if g.shift != nil {
		return g.shift.invalidate(g.path, rejected)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.token == rejected {
		g.token = ""
		return g.startPairing(ctx, problemExpired)
	}
	if g.pending.DeviceSecret != "" && time.Now().Before(g.validUntil) {
		return g.pending.instructions(problemExpired)
	}
	if g.token == "" || !time.Now().Before(g.validUntil) {
		g.pending, g.token = gatewayPairing{}, ""
		return g.startPairing(ctx, problemExpired)
	}
	return &toolProblem{Error: problemExpired, Message: "Access was renewed. Check the original request."}
}

// startPairing runs under mu. A link is returned only for a verified new pairing.
func (g *gateway) startPairing(ctx context.Context, reason string) *toolProblem {
	var p gatewayPairing
	status, err := g.post(ctx, routePair, "", struct{}{}, &p)
	if err != nil || (status != http.StatusOK && status != http.StatusCreated) ||
		p.VerificationURL != g.connectURL() || !codePattern.MatchString(p.Code) ||
		p.DeviceSecret == "" || p.ExpiresIn <= 0 || p.ExpiresIn > int(pairLifetime.Seconds()) {
		if reason == problemExpired {
			return &toolProblem{Error: reason, Message: "Access ended. No new connection code is available."}
		}
		return gatewayUnavailable()
	}
	g.pending, g.validUntil = p, time.Now().Add(time.Duration(p.ExpiresIn)*time.Second)
	return p.instructions(reason)
}

func (g *gateway) connectURL() string { return g.origin.String() + g.path + "/connect" }

func (g *gateway) browserRefreshRequired() *toolProblem {
	url := g.connectURL()
	if g.shift != nil {
		url = g.origin.String() + catalogPath
	}
	return &toolProblem{
		Error: problemBrowserRefreshRequired, VerificationURL: url,
		Message: "Ask the operator to open or refresh the admin page in the same browser session, then retry.",
	}
}

func (p gatewayPairing) instructions(code string) *toolProblem {
	return &toolProblem{
		Error: code, VerificationURL: p.VerificationURL, Code: p.Code,
		Message: "Ask the operator to open the verification URL, match the code and approve this connection.",
	}
}
