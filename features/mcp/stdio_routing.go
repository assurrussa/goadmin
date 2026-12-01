package mcp

import (
	"encoding/json"

	"github.com/google/jsonschema-go/jsonschema"
)

const (
	stepKind      = "kind"
	routingKey    = "$goadmin"
	stepConnect   = "open_connection"
	stepWait      = "wait_for_operator"
	stepRefresh   = "refresh_browser_session"
	stepReview    = "open_review"
	stepStatus    = "get_status"
	stepRetryRead = "retry_read"
	stepReconnect = "reconnect"
	stepCorrect   = "correct_input"
	stepStop      = "stop"
)

type toolRecovery struct {
	readTool   string
	statusTool string
	shift      *shiftClient
}

type routingStep struct {
	Kind      string `json:"kind"`
	URL       string `json:"url,omitempty"`
	Tool      string `json:"tool,omitempty"`
	RequestID string `json:"request_id,omitempty"` //nolint:tagliatelle // Public MCP schema.
}

type routingMetadata struct {
	Version           int          `json:"version"`
	NextAction        routingStep  `json:"next_action"` //nolint:tagliatelle // Public MCP schema.
	Resume            *routingStep `json:"resume,omitempty"`
	ReconnectTool     string       `json:"reconnect_tool,omitempty"`     //nolint:tagliatelle // Public MCP schema.
	CredentialStorage string       `json:"credential_storage,omitempty"` //nolint:tagliatelle // Public MCP schema.
}

func (r toolRecovery) steps(in map[string]json.RawMessage, value any, problem *toolProblem) routingMetadata {
	meta := routingMetadata{Version: 1, NextAction: routingStep{Kind: stepStop}}
	if r.shift != nil && r.shift.store.memoryOnly.Load() {
		meta.CredentialStorage = shiftMemoryOnly
	}
	if problem == nil {
		// A domain read may legitimately return fields named status or review_url.
		if r.statusTool != "" {
			fields, _ := value.(map[string]any)
			if fields[fieldStatus] == actionPending {
				url, _ := fields[fieldReviewURL].(string)
				meta.NextAction = routingStep{Kind: stepReview, URL: url}
			}
		}
		return meta
	}
	if problem.Error == problemInvalidInput {
		meta.NextAction.Kind = stepCorrect
		return meta
	}
	resume := routingStep{Kind: stepRetryRead, Tool: r.readTool}
	if r.statusTool != "" {
		var id string
		if json.Unmarshal(in[fieldRequestID], &id) != nil || !canonicalActionID(id) {
			return meta
		}
		resume = routingStep{Kind: stepStatus, Tool: r.statusTool, RequestID: id}
	}
	if problem.accessLost {
		meta.Resume = &resume
		return meta
	}
	switch problem.Error {
	case problemAuthorizationRequired:
		meta.NextAction = routingStep{Kind: stepConnect, URL: problem.VerificationURL}
		if r.shift != nil && r.statusTool != "" {
			meta.Resume = &resume
		}
	case "authorization_pending":
		meta.NextAction.Kind = stepWait
		if r.shift != nil && r.statusTool != "" {
			meta.Resume = &resume
		}
	case problemExpired:
		meta.Resume = &resume
		if problem.Code != "" && problem.VerificationURL != "" {
			meta.NextAction = routingStep{Kind: stepConnect, URL: problem.VerificationURL}
		} else if r.shift != nil {
			meta.NextAction = resume
		}
	case problemBrowserRefreshRequired:
		meta.NextAction = routingStep{Kind: stepRefresh, URL: problem.VerificationURL}
		meta.Resume = &resume
	case problemOutcomeUnknown:
		meta.NextAction = resume
	case problemUnavailable:
		if r.readTool != "" {
			meta.NextAction = resume
		}
	}
	meta.reconnect(problem, resume)
	return meta
}

func (m *routingMetadata) reconnect(problem *toolProblem, resume routingStep) {
	if problem.connectTool == "" {
		return
	}
	switch problem.Error {
	case problemAuthorizationRequired, "authorization_pending", problemExpired,
		problemBrowserRefreshRequired, problemOutcomeUnknown, problemUnavailable:
		m.Resume = &resume
		switch m.NextAction.Kind {
		case stepConnect, stepWait, stepRefresh:
			m.ReconnectTool = problem.connectTool
		default:
			m.NextAction = routingStep{Kind: stepReconnect, Tool: problem.connectTool}
		}
	}
}

func routingSchema() *jsonschema.Schema {
	variant := func(kind string, keys ...string) *jsonschema.Schema {
		s := objectSchema()
		s.Properties[stepKind] = &jsonschema.Schema{Type: string(Text), Enum: []any{kind}}
		s.Required = []string{stepKind}
		for _, k := range keys {
			s.Properties[k] = &jsonschema.Schema{Type: string(Text), MinLength: new(1)}
			s.Required = append(s.Required, k)
		}
		return s
	}
	status := func() *jsonschema.Schema { return variant(stepStatus, "tool", fieldRequestID) }
	read := func() *jsonschema.Schema { return variant(stepRetryRead, "tool") }
	s := objectSchema()
	s.Properties["version"] = &jsonschema.Schema{Type: "integer", Enum: []any{1}}
	s.Properties["next_action"] = &jsonschema.Schema{OneOf: []*jsonschema.Schema{
		variant(stepStop), variant(stepCorrect), variant(stepConnect, "url"), variant(stepWait),
		variant(stepRefresh, "url"), variant(stepReview, "url"), status(), read(), variant(stepReconnect, "tool"),
	}}
	s.Properties["resume"] = &jsonschema.Schema{OneOf: []*jsonschema.Schema{status(), read()}}
	s.Properties["reconnect_tool"] = &jsonschema.Schema{Type: string(Text), MinLength: new(1)}
	s.Properties["credential_storage"] = &jsonschema.Schema{Type: string(Text), Enum: []any{shiftMemoryOnly}}
	s.Required = []string{"version", "next_action"}
	return s
}
