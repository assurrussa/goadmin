package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"maps"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/host"
	internalauth "github.com/assurrussa/goadmin/internal/auth"
)

// The caller selects the entry from the live catalog and admits it before
// listing tools. The callbacks repeat admission when invoked, including within
// the shared delegated receipt transaction after acquiring the UUID lock.
func addRemoteOperationTools(
	server *sdk.Server, entry *catalogEntry, actor host.Actor, admit admitOperation, grantID string,
) error {
	if server == nil || entry == nil || actor.IsZero() || admit == nil {
		return errors.New("mcp: remote operation requires a server, catalog entry, actor, and admission")
	}
	switch entry.operation.Policy {
	case PolicyRead:
		h, ok := entry.handler.(*resourceHandler)
		if !ok || h == nil || h.reader == nil || (h.resource.Search == nil && h.resource.Detail == nil) {
			return errors.New("mcp: remote read operation requires a bound reader")
		}
		addRemoteReadTools(server, h, actor, admit)
	case PolicyDelegated:
		h, ok := entry.handler.(*actionHandler)
		if !ok || h == nil || h.delegated == nil || h.store.tx == nil {
			return errors.New("mcp: remote delegated operation requires a bound action store")
		}
		addRemoteDelegatedTools(server, h, actor, admit, remoteOperationAuthority{grantID: grantID, operationID: entry.operation.ID})
	default:
		return errors.New("mcp: operation policy is unsupported by remote dispatch")
	}
	return nil
}

func addRemoteReadTools(server *sdk.Server, h *resourceHandler, actor host.Actor, admit admitOperation) {
	d := h.resource.description()
	add := func(name, help string, input, output *jsonschema.Schema,
		read func(context.Context, host.Actor, map[string]json.RawMessage) (any, error),
	) {
		addAdminTool(server, name, help, input, output, toolRecovery{readTool: name},
			func(map[string]json.RawMessage) bool { return true },
			func(ctx context.Context, request map[string]json.RawMessage) (any, *toolProblem) {
				ctx = internalauth.WithCanonicalAuthorization(ctx)
				if err := admit(ctx); err != nil {
					return nil, remoteReadProblem(err)
				}
				value, err := read(ctx, actor, request)
				if err != nil {
					return nil, remoteReadProblem(err)
				}
				return value, nil
			})
	}
	if search := d.Search; search != nil {
		add(search.ToolName, search.Description, searchInput(*search), searchSchema(d.ID, search.Fields),
			func(ctx context.Context, actor host.Actor, request map[string]json.RawMessage) (any, error) {
				return h.searchRecords(ctx, actor, request)
			})
	}
	if detail := d.Detail; detail != nil {
		input := objectSchema()
		addParameter(input, detail.ID)
		add(detail.ToolName, detail.Description, input, recordSchema(d.ID, detail.Fields),
			func(ctx context.Context, actor host.Actor, request map[string]json.RawMessage) (any, error) {
				return h.getRecord(ctx, actor, request)
			})
	}
}

func remoteReadProblem(err error) *toolProblem {
	var fields crud.FieldErrors
	switch {
	case errors.Is(err, host.ErrReadSessionEnded):
		return remoteAuthorizationRequired()
	case errors.Is(err, host.ErrReadSessionDenied), errors.Is(err, crud.ErrDenied):
		return &toolProblem{accessLost: true, Error: problemDenied, Message: "Access to the operation was denied."}
	case errors.Is(err, crud.ErrNotFound):
		return &toolProblem{Error: problemNotFound, Message: "The record was not found."}
	case errors.Is(err, crud.ErrInvalidQuery), errors.As(err, &fields):
		return &toolProblem{Error: problemInvalidInput, Message: "The admin server rejected the input."}
	default:
		return gatewayUnavailable()
	}
}

func addRemoteDelegatedTools(
	server *sdk.Server, h *actionHandler, actor host.Actor, admit admitOperation, authority remoteOperationAuthority,
) {
	d := h.action.describe()
	d.Action.Policy = PolicyDelegated
	store := delegatedStore{actionStore: h.store, op: h.delegated}
	registerActionTools(server, d, nil, func(ctx context.Context, route string, in map[string]json.RawMessage) (any, *toolProblem) {
		lookup := route == fieldStatus
		ctx = internalauth.WithCanonicalAuthorization(ctx)
		if err := admit(ctx); err != nil {
			return nil, remoteDelegatedProblem(err, lookup)
		}
		if authority.grantID != "" {
			ctx = context.WithValue(ctx, remoteOperationKey{}, authority)
		}
		var requestID string
		if err := json.Unmarshal(in[fieldRequestID], &requestID); err != nil {
			return nil, remoteDelegatedProblem(errActionInvalid, lookup)
		}
		var receipt actionRequest
		var err error
		if lookup {
			receipt, err = store.lookup(ctx, actor, requestID, admit)
		} else {
			input := maps.Clone(in)
			delete(input, fieldRequestID)
			receipt, err = store.execute(ctx, actor, requestID, input, admit)
		}
		if err != nil {
			return nil, remoteDelegatedProblem(err, lookup)
		}
		return remoteDelegatedReceipt(h, d.Action, requestID, receipt)
	})
}

func remoteDelegatedReceipt(h *actionHandler, a *actionDescription, id string, r actionRequest) (any, *toolProblem) {
	_, historical := a.PreviousFields[r.Version]
	if r.State != actionSucceeded || r.RequestID != id || (r.Version != a.Version && !historical) {
		return nil, unknownActionOutcome()
	}
	fields, err := h.resultFields(r)
	if err != nil {
		return nil, unknownActionOutcome()
	}
	out := map[string]any{fieldRequestID: id, fieldStatus: r.State}
	for key, value := range fields {
		out[key] = value
	}
	return out, nil
}

func remoteAuthorizationRequired() *toolProblem {
	return &toolProblem{
		accessLost: true, Error: problemAuthorizationRequired, Message: "Authorize the OAuth connection again before retrying.",
	}
}

func remoteDelegatedProblem(err error, lookup bool) *toolProblem {
	switch {
	case errors.Is(err, errActionExpired), errors.Is(err, host.ErrReadSessionEnded):
		return remoteAuthorizationRequired()
	case errors.Is(err, errActionUnauthorized), errors.Is(err, host.ErrReadSessionDenied), errors.Is(err, crud.ErrDenied):
		if lookup {
			return deniedLookup()
		}
		return &toolProblem{accessLost: true, Error: problemDenied, Message: "The operator lacks access to this action."}
	case errors.Is(err, errActionInvalid), errors.Is(err, crud.ErrInvalidQuery):
		return &toolProblem{Error: problemInvalidInput, Message: "Check the declared parameters."}
	case errors.Is(err, errActionNotFound), errors.Is(err, crud.ErrNotFound):
		if lookup {
			return unknownActionOutcome()
		}
		return &toolProblem{Error: problemNotFound, Message: "The request or eligible record was not found."}
	case errors.Is(err, errActionConflict), errors.Is(err, crud.ErrConflict):
		return &toolProblem{Error: "conflict", Message: "The revision or request UUID conflicts with the submitted command."}
	default:
		return unknownActionOutcome()
	}
}
