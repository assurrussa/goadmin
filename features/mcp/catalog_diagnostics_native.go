package mcp

import (
	"errors"

	"github.com/assurrussa/goadmin/host"
)

type diagnosticReferenceLookup interface {
	diagnosticReference(s *catalogSession, matches func(string) bool) (string, error)
}

func (h *resourceHandler) diagnosticReference(s *catalogSession, matches func(string) bool) (string, error) {
	g := h.grants
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, grant := range g.tokens {
		if grant.owner == s.actor && matches(grant.code) {
			return grant.code, nil
		}
	}
	for _, pair := range g.devices {
		if grant := pair.approved; grant != nil && grant.owner == s.actor && matches(grant.code) {
			return grant.code, nil
		}
	}
	return "", nil
}

func (h *actionHandler) diagnosticReference(s *catalogSession, matches func(string) bool) (string, error) {
	browser, err := h.catalogBrowserID(s)
	if err != nil {
		return "", err
	}
	p := h.grants
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, grant := range p.active {
		if grant.actor == s.actor && grant.browser == browser && matches(grant.id) {
			return grant.id, nil
		}
	}
	for _, pair := range p.pending {
		grant := pair.grant
		if grant.actor == s.actor && grant.browser == browser && matches(grant.id) {
			return grant.id, nil
		}
	}
	return "", nil
}

func (s *shiftStore) diagnosticReference(owner shiftOwner, path string, matches func(string) bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, shift := range s.shifts {
		if grant := shift.grants[path]; shift.owner == owner && grant != nil && matches(grant.id) {
			return grant.id
		}
	}
	return ""
}

func (h catalogHandler) diagnoseShift(s *catalogSession, input catalogDiagnosticInput, path string,
	entry *catalogEntry, result catalogDiagnosticResult,
) (catalogDiagnosticResult, error) {
	owner, ok := s.shiftOwner()
	if !ok {
		return result, nil
	}
	connection, grant := h.catalog.shift.diagnosticGrant(owner, input.Path, input.ConnectionID, path)
	result.Connection = connection
	if connection != diagnosticActive {
		return result, nil
	}
	if grant == nil {
		result.Availability = diagnosticNotGranted
		return result, nil
	}
	if grant.operation != entry.operation {
		result.Availability = diagnosticStale
		return result, nil
	}
	err := diagnosticBinding(s, entry, grant.binding)
	return diagnosticNativeResult(result, err)
}

func (h catalogHandler) diagnoseIndividual(s *catalogSession, input catalogDiagnosticInput, path string,
	entry *catalogEntry, result catalogDiagnosticResult,
) (catalogDiagnosticResult, error) {
	connection := h.catalog.entries[input.Path]
	if connection == nil || connection.protected || connection.remoteOnly {
		return result, nil
	}
	binding, ok, err := diagnosticIndividualBinding(s, connection, input.ConnectionID)
	if err != nil || !ok {
		return result, err
	}
	result.Connection = diagnosticActive
	if input.Path != path {
		// An individual connection never delegates to a second resource.
		result.Availability = diagnosticNotGranted
		return result, nil
	}
	err = diagnosticBinding(s, entry, binding)
	return diagnosticNativeResult(result, err)
}

func diagnosticIndividualBinding(s *catalogSession, entry *catalogEntry, id string) (host.ReadSessionBinding, bool, error) {
	switch handler := entry.handler.(type) {
	case *resourceHandler:
		binding, ok := handler.grants.diagnosticBinding(s.actor, id)
		return binding, ok, nil
	case *actionHandler:
		browser, err := handler.catalogBrowserID(s)
		if catalogDenied(err) {
			err = nil
		}
		if err != nil || browser == "" {
			return host.ReadSessionBinding{}, false, err
		}
		binding, ok := handler.grants.diagnosticBinding(s.actor, browser, id)
		return binding, ok, nil
	}
	return host.ReadSessionBinding{}, false, nil
}

func diagnosticBinding(s *catalogSession, entry *catalogEntry, binding host.ReadSessionBinding) error {
	ctx := s.ctx.Context()
	switch handler := entry.handler.(type) {
	case *resourceHandler:
		ctx, actor, err := handler.resolveReadGrant(ctx, readGrant{owner: s.actor, binding: binding})
		if err != nil {
			return err
		}
		allowed, err := handler.checkShiftReadPermission(ctx, actor)
		if err == nil && !allowed {
			err = host.ErrReadSessionDenied
		}
		return err
	case *actionHandler:
		return handler.checkSession(ctx, binding)
	default:
		return host.ErrReadSessionEnded
	}
}

func diagnosticNativeResult(result catalogDiagnosticResult, err error) (catalogDiagnosticResult, error) {
	switch {
	case err == nil:
		result.Availability = diagnosticAvailable
	case errors.Is(err, host.ErrReadSessionDenied):
		return catalogDiagnosticResult{Connection: diagnosticNotChecked, Availability: diagnosticDenied}, nil
	case catalogDenied(err):
		result.Connection = diagnosticMissing
	default:
		return catalogDiagnosticResult{}, err
	}
	return result, nil
}

// These snapshots never prune, renew or retire grants. Lifecycle cleanup stays
// with the grant owners. The result only describes this instant.
func (s *shiftStore) diagnosticGrant(owner shiftOwner, anchorPath, id, targetPath string) (string, *shiftGrant) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, shift := range s.shifts {
		anchor := shift.grants[anchorPath]
		if shift.owner != owner || anchor == nil || anchor.id != id {
			continue
		}
		switch {
		case !shift.expires.After(now):
			return diagnosticExpired, nil
		case anchor.revoked:
			return diagnosticRevoked, nil
		case shift.ended:
			return diagnosticMissing, nil
		}
		grant := shift.grants[targetPath]
		if grant == nil || grant.revoked {
			return diagnosticActive, nil
		}
		return diagnosticActive, &shiftGrant{binding: grant.binding, operation: grant.operation}
	}
	return diagnosticMissing, nil
}

// An empty ID queries the current inventory only. Its binding is never used
// to authorize a specific connection.
func (h catalogHandler) hasNativeConnection(s *catalogSession, transport string) (bool, error) {
	if transport == diagnosticShift {
		owner, ok := s.shiftOwner()
		return ok && h.catalog.shift.hasDiagnosticConnection(owner), nil
	}
	for _, entry := range h.catalog.entries {
		if entry.protected || entry.remoteOnly {
			continue
		}
		_, exists, err := diagnosticIndividualBinding(s, entry, "")
		if exists || err != nil {
			return exists, err
		}
	}
	return false, nil
}

func (s *shiftStore) hasDiagnosticConnection(owner shiftOwner) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, shift := range s.shifts {
		if shift.owner != owner || shift.ended || !shift.expires.After(now) {
			continue
		}
		for _, grant := range shift.grants {
			if grant != nil && !grant.revoked {
				return true
			}
		}
	}
	return false
}

func (g *grantStore) diagnosticBinding(owner host.Actor, id string) (host.ReadSessionBinding, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	for _, grant := range g.tokens {
		if (id == "" || grant.code == id) && grant.owner == owner && grant.expires.After(now) {
			return grant.binding, true
		}
	}
	for _, pair := range g.devices {
		if grant := pair.approved; grant != nil && (id == "" || grant.code == id) && grant.owner == owner &&
			pair.until.After(now) && grant.expires.After(now) {
			return grant.binding, true
		}
	}
	return host.ReadSessionBinding{}, false
}

func (p *actionPairings) diagnosticBinding(owner host.Actor, browser, id string) (host.ReadSessionBinding, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	for _, grant := range p.active {
		if (id == "" || grant.id == id) && grant.id != "" && grant.actor == owner &&
			grant.browser == browser && grant.deadline.After(now) {
			return grant.session, true
		}
	}
	for _, pair := range p.pending {
		grant := pair.grant
		if (id == "" || grant.id == id) && grant.id != "" && grant.actor == owner && grant.browser == browser &&
			pair.deadline.After(now) && grant.deadline.After(now) {
			return grant.session, true
		}
	}
	return host.ReadSessionBinding{}, false
}
