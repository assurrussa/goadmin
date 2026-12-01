package mcp //nolint:testpackage // Verify internal catalog selection and grant snapshots.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/assurrussa/goadmin/host"
	"github.com/assurrussa/goadmin/hosttest"
)

type diagnosticCatalogAccess struct {
	allowed bool
	err     error
	grants  []catalogConnection
	called  *bool
}

const privateDiagnosticConnection = "private-connection"

func (a diagnosticCatalogAccess) available(*catalogSession) (bool, error) { return a.allowed, a.err }

func (a diagnosticCatalogAccess) shiftAvailable(*catalogSession) (bool, error) {
	return a.allowed, a.err
}

func (a diagnosticCatalogAccess) connections(*catalogSession) ([]catalogConnection, error) {
	return a.grants, nil
}

func (a diagnosticCatalogAccess) diagnosticReference(_ *catalogSession, matches func(string) bool) (string, error) {
	for _, grant := range a.grants {
		if matches(grant.ID) {
			return grant.ID, nil
		}
	}
	return "", a.err
}

func (a diagnosticCatalogAccess) shiftBinding(*catalogSession) catalogLogin { return catalogLogin{} }

func (a diagnosticCatalogAccess) renewShift(context.Context, shiftRenewal) error {
	return errors.New("unexpected renewal")
}

func (a diagnosticCatalogAccess) revokeOwn(_ *catalogSession, id string) (bool, error) {
	if id == privateDiagnosticConnection {
		*a.called = true
		return true, nil
	}
	return false, nil
}

func TestDiagnosisVisibilityAndHiddenOwnRevocation(t *testing.T) {
	const origin = "https://admin.example.test"
	const subject = "24b1f4b0-b0f3-454c-8452-e3b0a9bc122a"
	actor := host.Actor{AdminID: 1, SubjectID: subject}
	catalog, err := NewCatalog(origin)
	require.NoError(t, err)
	var revoked bool
	path := "/agent/private-resource"
	operationID := "private.operation"
	grants := []catalogConnection{{
		ID: privateDiagnosticConnection, Kind: string(PolicyConfirmed), ExpiresAt: time.Now().Add(time.Hour),
	}}
	entry := &catalogEntry{title: "Private operation", operation: OperationDescriptor{ID: operationID, Policy: PolicyConfirmed}}
	entry.handler = diagnosticCatalogAccess{
		allowed: true, called: &revoked,
		grants: grants,
	}
	catalog.entries[path] = entry
	app := fiber.New()
	ctx := app.AcquireCtx(&fasthttp.RequestCtx{})
	defer app.ReleaseCtx(ctx)
	s := &catalogSession{actor: actor, ctx: ctx}
	h := catalogHandler{catalog: catalog}
	opts := h.diagnosticOptions(s)
	require.Len(t, opts.Operations, 1)
	input := catalogDiagnosticInput{Transport: diagnosticIndividual, OperationID: operationID, Proof: opts.Operations[0].Proof}
	result, err := h.checkDiagnostic(s, input)
	require.NoError(t, err)
	require.Equal(t, diagnosticMissing, result.Connection)
	require.Equal(t, PolicyConfirmed, result.Policy)
	require.Equal(t, "connect_individual", result.next(input.Transport))
	restarted, err := NewCatalog(origin)
	require.NoError(t, err)
	restarted.entries = catalog.entries
	oldPage, err := (catalogHandler{catalog: restarted}).checkDiagnostic(s, input)
	require.NoError(t, err)
	require.Equal(t, diagnosticSelection, oldPage.Availability)
	require.Equal(t, "refresh_operations", oldPage.next(input.Transport))
	require.Empty(t, oldPage.Policy)

	entry.handler = diagnosticCatalogAccess{
		called: &revoked,
		grants: grants,
	}
	require.Empty(t, h.diagnosticOptions(s).Operations)
	hidden, err := h.checkDiagnostic(s, input)
	require.NoError(t, err)
	require.Equal(t, diagnosticDenied, hidden.Availability)
	require.Empty(t, hidden.Policy)
	unknown, err := h.checkDiagnostic(s, catalogDiagnosticInput{
		Transport: diagnosticIndividual, OperationID: "unknown.id", Proof: input.Proof,
	})
	require.NoError(t, err)
	require.Equal(t, oldPage, unknown)

	cards, err := h.nativeCatalogCards(s, true)
	require.NoError(t, err)
	require.Len(t, cards, 1)
	require.Empty(t, cards[0].Path)
	require.Empty(t, cards[0].Title)
	require.Empty(t, cards[0].Connections[0].Kind)
	require.NotEqual(t, privateDiagnosticConnection, cards[0].Connections[0].ID)
	require.Equal(t, 1, cards[0].Connections[0].Unavailable)
	serialized, err := json.Marshal(cards)
	require.NoError(t, err)
	for _, hidden := range []string{path, operationID, privateDiagnosticConnection, entry.title} {
		require.NotContains(t, string(serialized), hidden)
	}
	ref := cards[0].Connections[0].ID
	foundPath, foundID, err := h.ownIssuedRef(s, ref)
	require.NoError(t, err)
	require.Equal(t, path, foundPath)
	require.Equal(t, privateDiagnosticConnection, foundID)

	s.actor.AdminID++
	foundPath, foundID, err = h.ownIssuedRef(s, ref)
	require.NoError(t, err)
	require.Empty(t, foundPath)
	require.Empty(t, foundID)
	s.actor = actor

	entry.handler = diagnosticCatalogAccess{err: errors.New("temporary permission check failure")}
	require.True(t, h.diagnosticOptions(s).Unavailable)
	_, err = h.checkDiagnostic(s, input)
	require.ErrorContains(t, err, "temporary permission check failure")
	unknown, err = h.checkDiagnostic(s, catalogDiagnosticInput{
		Transport: diagnosticIndividual, OperationID: operationID, Proof: "unlisted",
	})
	require.NoError(t, err)
	require.Equal(t, oldPage, unknown)

	entry.handler = diagnosticCatalogAccess{
		called: &revoked,
		grants: grants,
	}
	h.app = host.WrapApp(hosttest.NewApp(t).App)
	bind, err := hosttest.WithActor(actor)
	require.NoError(t, err)
	browser := fiber.New()
	browser.Use(bind)
	h.register(browser)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, origin+catalogRevoke,
		bytes.NewBufferString(`{"path":"","connectionId":"`+ref+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	resp, err := browser.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	require.True(t, revoked)
	require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
}

func TestDiagnosisComparesOnlyTheSelectedShift(t *testing.T) {
	clock := time.Now()
	owner := shiftOwner{actor: host.Actor{AdminID: 1, SubjectID: "fixture-subject"}, browser: "current"}
	store := &shiftStore{
		now: func() time.Time { return clock },
		shifts: map[string]*workShift{
			"first": {owner: owner, expires: clock.Add(time.Hour), grants: map[string]*shiftGrant{
				"/agent/products": {id: "first-product"},
			}},
			"second": {owner: owner, expires: clock.Add(time.Hour), grants: map[string]*shiftGrant{
				"/agent/products": {id: "second-product"},
				"/agent/requests": {id: "second-request"},
			}},
		},
	}

	require.True(t, store.hasDiagnosticConnection(owner))
	state, grant := store.diagnosticGrant(owner, "/agent/products", "first-product", "/agent/requests")
	require.Equal(t, diagnosticActive, state)
	require.Nil(t, grant)
	state, grant = store.diagnosticGrant(owner, "/agent/products", "second-product", "/agent/requests")
	require.Equal(t, diagnosticActive, state)
	require.NotNil(t, grant)

	old := owner
	old.browser = "old"
	require.False(t, store.hasDiagnosticConnection(old))
	state, grant = store.diagnosticGrant(old, "/agent/products", "second-product", "/agent/requests")
	require.Equal(t, diagnosticMissing, state)
	require.Nil(t, grant)

	store.shifts["second"].grants["/agent/products"].revoked = true
	state, grant = store.diagnosticGrant(owner, "/agent/products", "second-product", "/agent/requests")
	require.Equal(t, diagnosticRevoked, state)
	require.Nil(t, grant)

	clock = clock.Add(time.Hour)
	require.False(t, store.hasDiagnosticConnection(owner))
	state, grant = store.diagnosticGrant(owner, "/agent/products", "first-product", "/agent/requests")
	require.Equal(t, diagnosticExpired, state)
	require.Nil(t, grant)
	require.Len(t, store.shifts, 2, "diagnosis does not clean or mutate grants")
}

func TestDiagnosisRemoteSnapshotStates(t *testing.T) {
	current := remoteGrantOperation{ID: "test.operation", Version: "2", Policy: PolicyConfirmed}
	require.Equal(t, diagnosticNotGranted, diagnosticRemoteAvailability(nil, current))
	old := current
	old.Version = "1"
	require.Equal(t, diagnosticStale, diagnosticRemoteAvailability([]remoteGrantOperation{old}, current))
	old = current
	old.Policy = PolicyRead
	require.Equal(t, diagnosticStale, diagnosticRemoteAvailability([]remoteGrantOperation{old}, current))
	old = current
	old.Fingerprint[0] = 7
	require.Equal(t, diagnosticStale, diagnosticRemoteAvailability([]remoteGrantOperation{old}, current))
	require.Equal(t, diagnosticAvailable, diagnosticRemoteAvailability([]remoteGrantOperation{current}, current))
}

func TestDiagnosisResolvesOpaqueNativeReferenceWithoutPruning(t *testing.T) {
	actor := host.Actor{AdminID: 1, SubjectID: "expired-reference-fixture"}
	catalog, err := NewCatalog("https://admin.example.test")
	require.NoError(t, err)
	const path = "/agent/hidden"
	grants := newGrantStore()
	grants.tokens[[32]byte{1}] = readGrant{code: privateDiagnosticConnection, owner: actor, expires: time.Now().Add(-time.Hour)}
	catalog.entries[path] = &catalogEntry{handler: &resourceHandler{grants: grants}}
	h := catalogHandler{catalog: catalog}
	s := &catalogSession{actor: actor}
	ref := h.issuedRef(actor, path, privateDiagnosticConnection)
	foundPath, foundID, err := h.ownIssuedRef(s, ref)
	require.NoError(t, err)
	require.Equal(t, path, foundPath)
	require.Equal(t, privateDiagnosticConnection, foundID)
	_, active := grants.diagnosticBinding(actor, privateDiagnosticConnection)
	require.False(t, active)
	active, err = h.hasNativeConnection(s, diagnosticIndividual)
	require.NoError(t, err)
	require.False(t, active)
	grants.tokens[[32]byte{2}] = readGrant{code: "new-grant", owner: actor, expires: time.Now().Add(time.Hour)}
	active, err = h.hasNativeConnection(s, diagnosticIndividual)
	require.NoError(t, err)
	require.True(t, active)
	require.Len(t, grants.tokens, 2)
}
