package mcp

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func addActionTools(server *sdk.Server, g *gateway, d description) {
	call := func(ctx context.Context, route string, in map[string]json.RawMessage) (any, *toolProblem) {
		return g.actionCall(ctx, route, in, d.Action)
	}
	registerActionTools(server, d, g.shift, call)
}

func registerActionTools(
	server *sdk.Server, d description, shift *shiftClient,
	call func(context.Context, string, map[string]json.RawMessage) (any, *toolProblem),
) {
	a := d.Action
	id := Parameter{
		Name: fieldRequestID, Kind: Text, Required: true,
		Description: "Canonical UUID. Save it before the first call and reuse it for the same operation.",
	}
	output := objectSchema()
	addParameter(output, id)
	states := []string{actionPending, actionSucceeded, actionDeclined, actionExpired, actionConflict}
	if a.Policy == PolicyDelegated {
		states = []string{actionSucceeded}
	} else {
		addParameter(output, Parameter{Name: fieldReviewURL, Kind: Text, Description: "Open in the approving native browser login."})
		addParameter(output, Parameter{Name: fieldExpiresAt, Kind: Text, Description: "Original deadline of a pending proposal."})
	}
	addParameter(output, Parameter{
		Name: fieldStatus, Kind: Text, Required: true,
		Description: "State of the saved request.",
		Enum:        states,
	})
	// Both output kinds are JSON strings. If a field changed kind, publish
	// the broader string schema and validate the specific receipt below.
	for _, version := range slices.Sorted(maps.Keys(a.PreviousFields)) {
		for _, field := range a.PreviousFields[version] {
			addParameter(output, Parameter{Name: field.Key, Kind: Text, Description: field.Description})
		}
	}
	for _, field := range a.Fields {
		kind := field.Kind
		if _, historical := output.Properties[field.Key]; historical {
			kind = Text
		}
		addParameter(output, Parameter{Name: field.Key, Kind: kind, Description: field.Description})
	}
	add := func(name, help, route string, fields []Parameter) {
		input := objectSchema()
		addParameter(input, id)
		for _, p := range fields {
			addParameter(input, p)
		}
		addAdminTool(server, name, help, input, output, toolRecovery{statusTool: a.Status, shift: shift},
			func(in map[string]json.RawMessage) bool {
				var rawID string
				if json.Unmarshal(in[fieldRequestID], &rawID) != nil || !canonicalActionID(rawID) {
					return false
				}
				return validActionParameters(fields, in, 1)
			}, func(ctx context.Context, in map[string]json.RawMessage) (any, *toolProblem) {
				return call(ctx, route, in)
			})
	}
	if a.Policy == PolicyDelegated {
		help := d.Description + " Executes immediately within the granted scope. Save the UUID before submitting."
		add(a.Propose, help, "execute", a.Parameters)
	} else {
		help := d.Description + " An operator confirms in the admin browser. Save the UUID before proposing."
		add(a.Propose, help, "propose", a.Parameters)
	}
	add(a.Status, "Retrieve the original request using its UUID, including after a lost response.", fieldStatus, nil)
}

func (g *gateway) actionCall(
	ctx context.Context, route string, in map[string]json.RawMessage, action *actionDescription,
) (any, *toolProblem) {
	token, problem := g.credential(ctx)
	if problem != nil {
		if action.Policy == PolicyDelegated && route == fieldStatus && problem.Error == problemDenied {
			problem = deniedLookup()
		} else if route == fieldStatus && problem.Error == problemUnavailable {
			problem = unknownActionOutcome()
		}
		return nil, g.recoverProtectedTools(problem)
	}
	var out map[string]json.RawMessage
	status, err := g.post(ctx, route, token, in, &out)
	if err != nil || status >= 500 {
		return nil, unknownActionOutcome()
	}
	if status != http.StatusOK {
		return nil, g.actionProblem(ctx, token, status, action.Policy == PolicyDelegated && route == fieldStatus)
	}
	var requested, id, state string
	if json.Unmarshal(in[fieldRequestID], &requested) != nil || json.Unmarshal(out[fieldRequestID], &id) != nil ||
		id != requested || json.Unmarshal(out[fieldStatus], &state) != nil {
		return nil, unknownActionOutcome()
	}
	result := map[string]any{fieldRequestID: id, fieldStatus: state}
	if action.Policy == PolicyDelegated && state != actionSucceeded {
		return nil, unknownActionOutcome()
	}
	switch state {
	case actionPending:
		var review string
		var expires time.Time
		if json.Unmarshal(out[fieldReviewURL], &review) != nil || review != g.origin.String()+g.path+"/requests/"+id ||
			json.Unmarshal(out[fieldExpiresAt], &expires) != nil || expires.IsZero() {
			return nil, unknownActionOutcome()
		}
		result[fieldReviewURL], result[fieldExpiresAt] = review, expires
	case actionSucceeded:
		if !action.decodeReceipt(out, result) {
			return nil, unknownActionOutcome()
		}
	case actionDeclined, actionConflict, actionExpired:
	default:
		return nil, unknownActionOutcome()
	}
	return result, nil
}

func (g *gateway) actionProblem(ctx context.Context, token string, status int, lookup bool) *toolProblem {
	switch status {
	case http.StatusUnauthorized:
		return g.recoverProtectedTools(g.expiredCredential(ctx, token))
	case http.StatusForbidden:
		if lookup {
			return g.recoverProtectedTools(deniedLookup())
		}
		return g.recoverProtectedTools(&toolProblem{Error: problemDenied, Message: "The operator lacks access to this action."})
	case http.StatusNotFound:
		if lookup {
			return unknownActionOutcome()
		}
		return &toolProblem{Error: problemNotFound, Message: "The request or eligible record was not found."}
	case http.StatusConflict:
		return &toolProblem{Error: "conflict", Message: "The revision or request UUID conflicts with the submitted command."}
	case http.StatusUnprocessableEntity, http.StatusBadRequest:
		return &toolProblem{Error: problemInvalidInput, Message: "Check the declared parameters."}
	default:
		return unknownActionOutcome()
	}
}

func (a *actionDescription) decodeReceipt(out map[string]json.RawMessage, result map[string]any) bool {
	var version string
	if json.Unmarshal(out[receiptSchemaKey], &version) != nil || version == "" {
		return false
	}
	fields := a.Fields
	if version != a.Version {
		previous, declared := a.PreviousFields[version]
		if !declared {
			return false
		}
		fields = previous
	}
	for _, f := range fields {
		raw, exists := out[f.Key]
		if !exists && f.Nullable {
			continue
		}
		value, ok := f.Kind.parse(raw)
		if !exists || !ok {
			return false
		}
		result[f.Key] = value
	}
	return true
}

func unknownActionOutcome() *toolProblem {
	return &toolProblem{
		Error:   problemOutcomeUnknown,
		Message: "Check the original UUID using the status tool once the server is reachable.",
	}
}

func deniedLookup() *toolProblem {
	return &toolProblem{
		accessLost: true, Error: problemOutcomeUnknown,
		Message: "Receipt access was denied. Keep the original UUID. Reconnect with permission before checking its status again.",
	}
}
