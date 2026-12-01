package mcp

import (
	"errors"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/host"
)

// ReadOperation registers one search or detail capability with its own stable
// ID, grant and data scope. Give each operation a distinct Resource.Path. Hosts
// can keep an existing combined reader on its legacy path during a transition.
type ReadOperation struct {
	Namespace, Key, Version string
	Group, Scope            string
	Resource                Resource
}

func (op ReadOperation) descriptor(cfg Config) (OperationDescriptor, error) {
	if cfg.Catalog == nil || !namePattern.MatchString(op.Namespace) || !namePattern.MatchString(op.Key) ||
		!namePattern.MatchString(op.Version) || !hasDescription(op.Group) || !hasDescription(op.Scope) ||
		(op.Resource.Search == nil) == (op.Resource.Detail == nil) {
		return OperationDescriptor{}, errors.New("mcp: a read operation requires a catalog, ID, version, group, scope and one tool")
	}
	return OperationDescriptor{
		ID: op.Namespace + "." + op.Key, Group: op.Group, Version: op.Version, Scope: op.Scope, Policy: PolicyRead,
	}, nil
}

// Module binds this operation to a custom actor-scoped reader.
func (op ReadOperation) Module(cfg Config, reader Reader) (host.Module, error) {
	d, err := op.descriptor(cfg)
	if err != nil {
		return host.Module{}, err
	}
	return readModule(cfg, op.Resource, reader, &d)
}

// Adapter binds this operation to the actor-scoped reader of a CRUD owner.
func (op ReadOperation) Adapter(cfg Config) (crud.ReadOnlyAdapter, error) {
	d, err := op.descriptor(cfg)
	if err != nil {
		return crud.ReadOnlyAdapter{}, err
	}
	return readAdapter(cfg, op.Resource, &d)
}
