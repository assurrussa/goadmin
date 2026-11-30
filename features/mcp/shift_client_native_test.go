package mcp //nolint:testpackage // Exercise the native keychain used by the stdio provider.

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

func TestShiftNativeKeychainRoundTrip(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("GOADMIN_MCP_TEST_KEYCHAIN") != "1" {
		t.Skip("set GOADMIN_MCP_TEST_KEYCHAIN=1 to exercise the macOS Keychain")
	}
	public, private, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	// An isolated, synthetic configuration keeps this test away from user's entries.
	const path = "/agent/test"
	g, err := newGateway("https://"+hex.EncodeToString(public[:16])+".example.invalid", path)
	require.NoError(t, err)
	var stderr bytes.Buffer
	first := newShiftClient(g, []string{path}, osShiftKeychain, &stderr)
	t.Cleanup(func() {
		err := keyring.Delete(shiftKeychainService, first.store.account)
		if !errors.Is(err, keyring.ErrNotFound) {
			require.NoError(t, err)
		}
	})
	require.Empty(t, first.store.load())
	deadline := time.Now().UTC().Add(time.Hour)
	pairing := gatewayPairing{
		Code: testPairingCode, DeviceSecret: shiftTestOpaque(2),
		VerificationURL: g.origin.String() + shiftConsentPath, ExpiresIn: 60,
	}
	first.store.save(savedShift{ExpiresAt: deadline, Seed: private.Seed(), Pairing: &pairing})
	require.False(t, first.store.memoryOnly.Load(), stderr.String())
	second := newShiftClient(g, []string{path}, osShiftKeychain, &stderr)
	second.restore(g)
	require.Equal(t, pairing, second.pending)
	require.Equal(t, private.Seed(), second.pendingSeed)

	want := savedShift{ID: shiftTestOpaque(1), ExpiresAt: deadline, Seed: private.Seed(), Granted: 1}
	second.store.save(want)
	require.Equal(t, want, first.store.load())
	require.Empty(t, stderr.String())
}
