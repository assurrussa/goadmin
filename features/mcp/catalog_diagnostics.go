package mcp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/assurrussa/goadmin/host"
)

const (
	diagnosticRemote     = "remote"
	diagnosticShift      = "shift"
	diagnosticIndividual = "individual"

	diagnosticAvailable   = "available"
	diagnosticNotGranted  = "not_granted"
	diagnosticDenied      = "permission_denied"
	diagnosticStale       = "consent_stale"
	diagnosticUnavailable = "check_unavailable"
	diagnosticNotChecked  = "not_checked"
	diagnosticSelection   = "selection_unavailable"
	diagnosticChoose      = "choose_connection"

	diagnosticMissing = "not_found"
	diagnosticActive  = "active"
	diagnosticExpired = "expired"
	diagnosticRevoked = "revoked"
)

type catalogDiagnosticOperation struct {
	catalogGrantedOp
	Transports []string `json:"transports"`
	Proof      string   `json:"proof"`
}

type catalogDiagnosticOptions struct {
	Operations  []catalogDiagnosticOperation `json:"operations"`
	Transports  []string                     `json:"transports"`
	Unavailable bool                         `json:"unavailable,omitempty"`
}

type catalogDiagnosticInput struct {
	Transport    string `json:"transport"`
	Path         string `json:"path"`
	ConnectionID string `json:"connectionId"`
	OperationID  string `json:"operationId"`
	Proof        string `json:"proof"`
}

type catalogDiagnosticResult struct {
	Connection   string          `json:"connection"`
	Availability string          `json:"availability"`
	Policy       OperationPolicy `json:"policy,omitempty"`
	Next         string          `json:"next,omitempty"`
	CheckedAt    time.Time       `json:"checkedAt"`
}

func (h catalogHandler) diagnosticOptions(s *catalogSession) catalogDiagnosticOptions {
	options := catalogDiagnosticOptions{Operations: []catalogDiagnosticOperation{}, Transports: []string{}}
	if h.catalog.remote != nil {
		options.Transports = append(options.Transports, diagnosticRemote)
	}
	if h.catalog.shift != nil {
		options.Transports = append(options.Transports, diagnosticShift)
	}
	for _, entry := range h.catalog.entries {
		if !entry.remoteOnly && !entry.protected {
			options.Transports = append(options.Transports, diagnosticIndividual)
			break
		}
	}
	var remoteEntries []remoteConsentEntry
	if remote := h.catalog.remote; remote != nil {
		entries, err := remote.consentEntries(s.ctx.Context(), s.actor, remoteScopes)
		options.Unavailable = err != nil && !errors.Is(err, errRemoteGrantUnavailable)
		remoteEntries = entries
	}
	remoteIDs := make(map[string]bool, len(remoteEntries))
	for _, entry := range remoteEntries {
		remoteIDs[entry.ID] = true
	}
	for _, entry := range h.catalog.entries {
		op := catalogDiagnosticOperation{
			catalogGrantedOp: catalogGrantedOp{ID: entry.operation.ID, Title: entry.title, Policy: entry.operation.Policy},
		}
		if remoteIDs[op.ID] {
			op.Transports = append(op.Transports, diagnosticRemote)
		}
		native, err := h.visibleNativeTransports(s, entry)
		op.Transports = append(op.Transports, native...)
		options.Unavailable = options.Unavailable || (err != nil && !catalogDenied(err))
		if len(op.Transports) != 0 {
			op.Proof = h.operationProof(s.actor, op.ID)
			options.Operations = append(options.Operations, op)
		}
	}
	slices.SortFunc(options.Operations, func(a, b catalogDiagnosticOperation) int {
		if order := strings.Compare(a.Title, b.Title); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return options
}

func (h catalogHandler) visibleNativeTransports(s *catalogSession, entry *catalogEntry) ([]string, error) {
	if entry.remoteOnly {
		return nil, nil
	}
	allowed, err := entry.handler.shiftAvailable(s)
	if !allowed || err != nil {
		return nil, err
	}
	var transports []string
	if h.catalog.shift != nil {
		transports = append(transports, diagnosticShift)
	}
	if !entry.protected {
		transports = append(transports, diagnosticIndividual)
	}
	return transports, nil
}

func (h catalogHandler) diagnose(c fiber.Ctx) error {
	s, err := h.session(c)
	if err != nil {
		return err
	}
	if len(c.Request().Header.PeekAll("Authorization")) != 0 {
		return agentJSON(c, http.StatusForbidden, problemDenied)
	}
	var input catalogDiagnosticInput
	if !readAgentJSON(c, &input) || !input.valid() {
		return agentJSON(c, http.StatusUnprocessableEntity, "invalid_request")
	}

	result, err := h.checkDiagnostic(s, input)
	if err != nil {
		result = catalogDiagnosticResult{Connection: diagnosticNotChecked, Availability: diagnosticUnavailable}
	}
	result.Next = result.next(input.Transport)
	result.CheckedAt = time.Now().UTC()
	return c.JSON(result)
}

func (input catalogDiagnosticInput) valid() bool {
	return slices.Contains([]string{diagnosticRemote, diagnosticShift, diagnosticIndividual}, input.Transport) &&
		input.OperationID != "" && len(input.OperationID) <= maxRequestSize &&
		(input.ConnectionID != "" || input.Path == "") &&
		(input.Transport != diagnosticRemote || input.Path == "")
}

func (h catalogHandler) checkDiagnostic(s *catalogSession, input catalogDiagnosticInput) (catalogDiagnosticResult, error) {
	// Outdated pages and fabricated references follow the same neutral path.
	// A valid proof is still no substitute for current visibility checks.
	invalid := catalogDiagnosticResult{Connection: diagnosticNotChecked, Availability: diagnosticSelection}
	denied := catalogDiagnosticResult{Connection: diagnosticNotChecked, Availability: diagnosticDenied}
	if !hmac.Equal([]byte(input.Proof), []byte(h.operationProof(s.actor, input.OperationID))) {
		return invalid, nil
	}
	var path string
	var entry *catalogEntry
	for candidate, operation := range h.catalog.entries {
		if operation.operation.ID == input.OperationID {
			path, entry = candidate, operation
			break
		}
	}
	if entry == nil {
		return invalid, nil
	}
	if input.Transport == diagnosticRemote {
		if h.catalog.remote == nil {
			return denied, nil
		}
		return h.catalog.remote.diagnoseConnection(s.ctx.Context(), s.actor, input.ConnectionID, entry)
	}
	if entry.remoteOnly || (input.Transport == diagnosticIndividual && entry.protected) ||
		(input.Transport == diagnosticShift && h.catalog.shift == nil) {
		return denied, nil
	}
	allowed, err := entry.handler.shiftAvailable(s)
	if err != nil && !catalogDenied(err) {
		return catalogDiagnosticResult{}, err
	}
	if errors.Is(err, host.ErrReadSessionEnded) || errors.Is(err, host.ErrExternalRecoveryRequired) {
		return catalogDiagnosticResult{Connection: diagnosticMissing, Availability: diagnosticNotChecked}, nil
	}
	if !allowed {
		return denied, nil
	}
	result := catalogDiagnosticResult{
		Connection: diagnosticMissing, Availability: diagnosticNotChecked, Policy: entry.operation.Policy,
	}
	if input.ConnectionID == "" {
		exists, err := h.hasNativeConnection(s, input.Transport)
		if exists {
			result.Connection, result.Availability = diagnosticActive, diagnosticChoose
		}
		return result, err
	}
	if input.Path == "" {
		input.Path, input.ConnectionID, err = h.ownIssuedRef(s, input.ConnectionID)
		if err != nil {
			return catalogDiagnosticResult{}, err
		}
	}
	if input.Transport == diagnosticShift {
		return h.diagnoseShift(s, input, path, entry, result)
	}
	return h.diagnoseIndividual(s, input, path, entry, result)
}

func (r catalogDiagnosticResult) next(transport string) string {
	switch r.Availability {
	case diagnosticDenied:
		return "check_role"
	case diagnosticChoose:
		return "refresh_connections"
	case diagnosticSelection:
		return "refresh_operations"
	case diagnosticUnavailable:
		return "retry"
	case diagnosticAvailable:
		return "check_client"
	}
	disconnected := r.Connection == diagnosticMissing || r.Connection == diagnosticExpired || r.Connection == diagnosticRevoked
	if r.Policy != "" && (disconnected || r.Availability == diagnosticNotGranted || r.Availability == diagnosticStale) {
		return "connect_" + transport
	}
	return ""
}

func (h catalogHandler) operationProof(actor host.Actor, id string) string {
	return h.issuedRef(actor, "\x00operation", id)
}

func (h catalogHandler) issuedRef(actor host.Actor, path, id string) string {
	mac := hmac.New(sha256.New, []byte(h.catalog.issuedRefKey))
	_, _ = fmt.Fprintf(mac, "%d\x00%s\x00%s\x00%s", actor.AdminID, actor.SubjectID, path, id)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// The opaque handle keeps resource paths out of the browser when the current
// role cannot see them. Resolve it only against the current operator's grants.
func (h catalogHandler) ownIssuedRef(s *catalogSession, ref string) (path, id string, err error) {
	decoded, ok := shiftDecode(ref, sha256.Size)
	if !ok {
		return "", "", nil
	}
	var checkErr error
	var owner shiftOwner
	var hasShiftOwner bool
	if h.catalog.shift != nil {
		owner, hasShiftOwner = s.shiftOwner()
	}
	for path, entry := range h.catalog.entries {
		if entry.remoteOnly {
			continue
		}
		matches := func(id string) bool {
			candidate, _ := shiftDecode(h.issuedRef(s.actor, path, id), sha256.Size)
			return hmac.Equal(decoded, candidate)
		}
		if hasShiftOwner {
			if id := h.catalog.shift.diagnosticReference(owner, path, matches); id != "" {
				return path, id, nil
			}
		}
		lookup, ok := entry.handler.(diagnosticReferenceLookup)
		if !ok {
			continue
		}
		id, err := lookup.diagnosticReference(s, matches)
		if id != "" && err == nil {
			return path, id, nil
		}
		if err != nil && !catalogDenied(err) {
			checkErr = err
		}
	}
	return "", "", checkErr
}
