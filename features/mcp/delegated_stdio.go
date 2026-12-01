package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Until consent, the client exposes only a connection tool for the configured
// path. The operator's permission check precedes the private schema response.
func protectedDescription(path string) description {
	digest := sha256.Sum256([]byte(path))
	return description{
		Version: 3, Protected: true, Name: "goadmin_connect_" + hex.EncodeToString(digest[:8]),
		Description: "Connect to the configured admin capability. After authorization, list tools again.",
	}
}

type protectedRegistry struct {
	mu        sync.Mutex
	server    *sdk.Server
	names     map[string]string
	protected []*protectedToolSet
}

type protectedToolSet struct {
	gateway    *gateway
	installed  []string
	generation uint64
}

func newProtectedRegistry(server *sdk.Server, names map[string]string) *protectedRegistry {
	r := &protectedRegistry{server: server, names: names}
	server.AddReceivingMiddleware(r.recheckTools)
	return r
}

// remove invalidates any pending check or bootstrap. The caller holds r.mu.
func (r *protectedRegistry) remove(set *protectedToolSet) {
	set.generation++
	if len(set.installed) == 0 {
		return
	}
	r.server.RemoveTools(set.installed...)
	for _, name := range set.installed {
		delete(r.names, name)
	}
	set.installed = nil
}

func (r *protectedRegistry) add(g *gateway, bootstrap description) {
	set := &protectedToolSet{gateway: g}
	r.protected = append(r.protected, set)
	g.connectTool = bootstrap.Name
	g.hideProtected = func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.remove(set)
	}
	output := objectSchema()
	addParameter(output, Parameter{Name: fieldStatus, Kind: Text, Required: true, Description: "Connection state."})
	addReadTool(r.server, g, bootstrap.Name, bootstrap.Description, objectSchema(), output,
		func(in map[string]json.RawMessage) bool { return len(in) == 0 },
		func(ctx context.Context, _ map[string]json.RawMessage) (any, *toolProblem) {
			r.mu.Lock()
			observed := set.generation
			r.mu.Unlock()
			token, problem := g.credential(ctx)
			if problem != nil {
				g.hideProtected()
				return nil, problem
			}
			d, problem := g.describeProtected(ctx, token)
			if problem != nil {
				g.hideProtected()
				return nil, problem
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if observed != set.generation {
				// A denial observed since this fetch started invalidated the schema.
				return nil, gatewayUnavailable()
			}
			if len(set.installed) == 0 {
				names := d.toolNames()
				for _, name := range names {
					if _, taken := r.names[name]; taken {
						return nil, gatewayUnavailable()
					}
				}
				for _, name := range names {
					r.names[name] = g.path
				}
				addResourceTools(r.server, g, d)
				set.installed = names
			}
			return map[string]any{fieldStatus: "connected"}, nil
		})
}

type protectedCheck struct {
	set        *protectedToolSet
	names      []string
	generation uint64
	validUntil time.Time
}

func (r *protectedRegistry) recheckTools(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		if _, ok := req.(*sdk.ListToolsRequest); !ok || len(r.protected) == 0 {
			return next(ctx, method, req)
		}

		checked := make(map[*protectedToolSet]protectedCheck, len(r.protected))
		for {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			r.mu.Lock()
			pending := r.unchecked(checked)
			if len(pending) == 0 {
				break
			}
			r.mu.Unlock()

			var probes sync.WaitGroup
			for i := range pending {
				probes.Go(func() { pending[i].verify(ctx) })
			}
			probes.Wait()
			for _, check := range pending {
				checked[check.set] = check
			}
		}
		// Keep registration stable through the SDK's paginated snapshot.
		defer r.mu.Unlock()
		return next(ctx, method, req)
	}
}

// unchecked applies check results only to the generation they verified, then
// snapshots any tools installed while those checks were in flight.
func (r *protectedRegistry) unchecked(checked map[*protectedToolSet]protectedCheck) []protectedCheck {
	var pending []protectedCheck
	for _, set := range r.protected {
		if len(set.installed) == 0 {
			continue
		}
		if check, ok := checked[set]; ok && check.generation == set.generation {
			if !set.gateway.shift.now().Before(check.validUntil) {
				r.remove(set)
			}
			continue
		}
		pending = append(pending, protectedCheck{set: set, names: set.installed, generation: set.generation})
	}
	return pending
}

func (c *protectedCheck) verify(ctx context.Context) {
	g := c.set.gateway
	token, until := g.shift.cachedProtectedToken(g.path)
	if token == "" {
		return
	}
	d, problem := g.describeProtected(ctx, token)
	if problem == nil && slices.Equal(c.names, d.toolNames()) {
		c.validUntil = until
	}
}

// Listing only uses an existing bearer and never runs the shift handshake.
func (s *shiftClient) cachedProtectedToken(path string) (string, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token := s.tokens[path]
	until := minTime(token.until, s.saved.ExpiresAt)
	if s.denied || s.saved.ID == "" || !s.now().Before(until) {
		return "", time.Time{}
	}
	return token.value, until
}

func (g *gateway) describeProtected(ctx context.Context, token string) (description, *toolProblem) {
	var d description
	var serverError string
	status, err := g.postPath(ctx, g.path+"/describe", token, struct{}{}, &d, &serverError)
	if err != nil {
		return description{}, gatewayUnavailable()
	}
	switch status {
	case http.StatusUnauthorized:
		return description{}, g.expiredCredential(ctx, token)
	case http.StatusForbidden:
		return description{}, &toolProblem{Error: problemDenied, Message: "Access to this operation was denied."}
	case http.StatusConflict:
		if serverError == problemBrowserRefreshRequired {
			return description{}, g.browserRefreshRequired()
		}
	case http.StatusOK:
		if d.validate() == nil && !d.Protected && (d.Action == nil || d.Action.Policy == PolicyDelegated) {
			return d, nil
		}
	}
	return description{}, gatewayUnavailable()
}
