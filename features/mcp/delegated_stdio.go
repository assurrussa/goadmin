package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"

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
	mu     sync.Mutex
	server *sdk.Server
	names  map[string]string
}

func (r *protectedRegistry) add(g *gateway, bootstrap description) {
	var installed []string
	var generation uint64
	g.hideProtected = func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		generation++
		if len(installed) == 0 {
			return
		}
		r.server.RemoveTools(installed...)
		for _, name := range installed {
			delete(r.names, name)
		}
		installed = nil
	}
	output := objectSchema()
	addParameter(output, Parameter{Name: fieldStatus, Kind: Text, Required: true, Description: "Connection state."})
	addReadTool(r.server, g, bootstrap.Name, bootstrap.Description, objectSchema(), output,
		func(in map[string]json.RawMessage) bool { return len(in) == 0 },
		func(ctx context.Context, _ map[string]json.RawMessage) (any, *toolProblem) {
			r.mu.Lock()
			observed := generation
			r.mu.Unlock()
			token, problem := g.credential(ctx)
			if problem != nil {
				g.hideProtected()
				return nil, problem
			}
			var d description
			status, err := g.post(ctx, "describe", token, struct{}{}, &d)
			if err != nil || status != http.StatusOK {
				g.hideProtected()
				switch status {
				case http.StatusUnauthorized:
					return nil, g.expiredCredential(ctx, token)
				case http.StatusForbidden:
					return nil, &toolProblem{Error: problemDenied, Message: "Access to this operation was denied."}
				}
				return nil, gatewayUnavailable()
			}
			if d.validate() != nil || d.Protected || d.Action != nil && d.Action.Policy != PolicyDelegated {
				g.hideProtected()
				return nil, gatewayUnavailable()
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if observed != generation {
				// A denial observed since this fetch started invalidated the schema.
				return nil, gatewayUnavailable()
			}
			if len(installed) == 0 {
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
				installed = names
			}
			return map[string]any{fieldStatus: "connected"}, nil
		})
}
