package mcp

import (
	"context"
	"encoding/json"
	"maps"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	integrationroles "github.com/assurrussa/goadmin/internal/auth"
)

func addRemoteConfirmedTools(server *sdk.Server, entry *catalogEntry, grant remoteGrant, admit admitOperation) error {
	h, ok := entry.handler.(*actionHandler)
	if !ok || h.delegated != nil || entry.operation.Policy != PolicyConfirmed || grant.ID == uuid.Nil || admit == nil {
		return errRemoteGrantUnavailable
	}
	d := h.action.describe()
	store := h.store.withTransport(actionRemote)
	registerActionTools(server, d, nil, func(ctx context.Context, route string, in map[string]json.RawMessage) (any, *toolProblem) {
		lookup := route == fieldStatus
		ctx = integrationroles.WithCanonicalAuthorization(ctx)
		if err := admit(ctx); err != nil {
			return nil, remoteDelegatedProblem(err, lookup)
		}
		var id string
		if err := json.Unmarshal(in[fieldRequestID], &id); err != nil || !canonicalActionID(id) {
			return nil, remoteDelegatedProblem(errActionInvalid, lookup)
		}
		var r actionRequest
		var err error
		if lookup {
			r, err = store.remoteStatus(ctx, grant, id, admit)
		} else {
			input := maps.Clone(in)
			delete(input, fieldRequestID)
			r, err = store.propose(ctx, grant.Actor, actionProposal{
				RequestID: id, Input: input, BindingID: grant.ID.String(), ExpiresAt: grant.ExpiresAt, RemoteGrantID: grant.ID,
			}, func(ctx context.Context, _ ActionTx) (time.Time, error) {
				return grant.ExpiresAt, admit(ctx)
			})
		}
		if err != nil {
			return nil, remoteDelegatedProblem(err, lookup)
		}
		out, err := h.wireResult(r)
		if err != nil {
			return nil, unknownActionOutcome()
		}
		delete(out, receiptSchemaKey)
		return map[string]any(out), nil
	})
	return nil
}

func (s actionStore) remoteStatus(
	ctx context.Context, grant remoteGrant, id string, admit admitOperation,
) (actionRequest, error) {
	return s.run(ctx, func(ctx context.Context, _ pgx.Tx) (actionRequest, error) {
		r, err := s.status(ctx, grant.Actor, id)
		if err != nil {
			return actionRequest{}, err
		}
		if r.RemoteGrantID != grant.ID {
			return actionRequest{}, errActionUnknown
		}
		if err := admit(ctx); err != nil {
			return actionRequest{}, err
		}
		return r, nil
	})
}
