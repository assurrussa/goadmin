package mcp //nolint:testpackage // Exercise consent transitions in the private registry.

import (
	"net/http"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVerifiedShiftConsentCanBeDeniedAfterAllPermissionsDisappear(t *testing.T) {
	store, owner, key, _, _ := shiftTestStore(t)
	code, secret, ok := store.start(netip.MustParseAddr("192.0.2.25"), []string{testShiftRead}, key, false)
	require.True(t, ok)
	pending, ok := store.requested(code, owner)
	require.True(t, ok)
	_, ok = store.verify(pending.id, owner, nil)
	require.False(t, ok, "a browser without eligible resources cannot claim a new request")
	_, ok = store.verify(pending.id, owner, []string{testShiftRead})
	require.True(t, ok)
	consent, ok := store.verify(pending.id, owner, nil)
	require.True(t, ok)
	require.Equal(t, pending.id, consent.id)
	require.Empty(t, consent.paths)

	_, status := store.checkApproval(consent.id, owner, []string{testShiftRead})
	require.Equal(t, http.StatusConflict, status, "a stale tab cannot grant the old selection")
	other := owner
	other.browser = "another-browser"
	_, status = store.deny(consent.id, other)
	require.Equal(t, http.StatusNotFound, status)
	decision, status := store.deny(consent.id, owner)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, shiftDenied, decision.Status)
	_, status = store.exchange(secret)
	require.Equal(t, http.StatusForbidden, status)
}
