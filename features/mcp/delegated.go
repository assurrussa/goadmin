package mcp

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/assurrussa/goadmin/host"
)

// OperationPolicy specifies what the operator authorizes when granting access.
type OperationPolicy string

const (
	PolicyRead      OperationPolicy = "read"
	PolicyConfirmed OperationPolicy = "confirmed"
	PolicyDelegated OperationPolicy = "delegated"
)

// OperationDescriptor identifies a capability independently of its route and
// tool names. Version covers its permission, scope, normalization and effect.
type OperationDescriptor struct {
	ID      string          `json:"operationId"`
	Group   string          `json:"group"`
	Version string          `json:"version"`
	Scope   string          `json:"scope,omitempty"`
	Policy  OperationPolicy `json:"policy"`
}

// OperationResult is the terminal receipt. RecordID is used to reauthorize
// subsequent reads and replays. Fields contains only declared result fields.
type OperationResult struct {
	RecordID string
	Revision string
	Fields   map[string]string
}

// DelegatedOperation provides one explicitly granted mutation. Namespace and
// Key form a stable operation ID. Changing authorization or mutation semantics
// requires a new Version. The host owns object authorization and domain rules.
type DelegatedOperation struct {
	Namespace, Key, Version  string
	Group, Scope             string
	Path, Title, Description string
	ExecuteTool, StatusTool  string
	Permissions              []host.PermissionKey
	Parameters               []Parameter
	ResultFields             []Field
	PreviousResultFields     map[string][]Field
	Requires                 []string
	// RemoteOnly exposes this operation through Remote MCP consent and tools.
	// The host must supply a catalog. No native device endpoints are mounted.
	RemoteOnly bool

	// Normalize returns deterministic JSON including the target and expected
	// revision. Earlier versions must remain available for receipt replay.
	Normalize func(version string, input map[string]json.RawMessage) (json.RawMessage, error)
	// Apply checks current owner, scope, state and revision, then writes the
	// mutation, audit and any outbox entries together through tx.
	Apply func(ctx context.Context, tx ActionTx, actor host.Actor, input json.RawMessage, requestID string) (OperationResult, error)
	// AuthorizeReceipt checks current object access without requiring the old
	// revision. Deny or return ErrActionNotFound if the receipt is no longer visible.
	AuthorizeReceipt func(ctx context.Context, tx ActionTx, actor host.Actor, recordID string) error
}

// DelegatedModule mounts the execute and status tools for an independent
// consent path. This operation requires explicit selection in a catalog shift.
func DelegatedModule(cfg Config, op DelegatedOperation) (host.Module, error) {
	if cfg.Catalog == nil || !hasDescription(op.Group) || !hasDescription(op.Scope) ||
		op.Normalize == nil || op.Apply == nil || op.AuthorizeReceipt == nil {
		return host.Module{}, errors.New("mcp: delegated operation requires a catalog, group, scope and scoped handlers")
	}
	action := Action{
		Namespace: op.Namespace, Key: op.Key, Version: op.Version,
		Path: op.Path, Title: op.Title, Description: op.Description,
		ProposeTool: op.ExecuteTool, StatusTool: op.StatusTool,
		Permissions: op.Permissions, Parameters: op.Parameters, ResultFields: op.ResultFields,
		PreviousResultFields: op.PreviousResultFields, Requires: op.Requires, Normalize: op.Normalize,
	}
	return newActionModule(cfg, action, &op)
}
