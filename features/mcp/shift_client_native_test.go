package mcp //nolint:testpackage // Clean up the synthetic entry in the native keychain.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

func TestShiftNativeKeychainRoundTrip(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("GOADMIN_MCP_TEST_KEYCHAIN") != "1" {
		t.Skip("set GOADMIN_MCP_TEST_KEYCHAIN=1 to exercise the macOS Keychain")
	}
	fixture, origin := newShiftClientFixture(t)
	paths := []string{"/a", "/b"}
	g, err := newGateway(origin, paths[0])
	require.NoError(t, err)
	account := shiftKeychainAccount(g.origin, paths)
	t.Cleanup(func() {
		err := keyring.Delete(shiftKeychainService, account)
		if !errors.Is(err, keyring.ErrNotFound) {
			require.NoError(t, err)
		}
	})

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	dir := t.TempDir()
	binary, config := filepath.Join(dir, "goadmin-mcp"), filepath.Join(dir, "config.json")
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/goadmin-mcp")
	build.Dir = "../.."
	log, err := build.CombinedOutput()
	require.NoError(t, err, string(log))
	raw, err := json.Marshal(struct {
		Version       int      `json:"version"`
		AdminURL      string   `json:"admin_url"`      //nolint:tagliatelle // v1 config.
		ResourcePaths []string `json:"resource_paths"` //nolint:tagliatelle // v1 config.
	}{Version: 1, AdminURL: origin, ResourcePaths: paths})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(config, raw, 0o600))

	connect := func() *sdk.ClientSession {
		t.Helper()
		cmd := exec.CommandContext(ctx, binary, "-config", config)
		cmd.Stderr = os.Stderr
		client := sdk.NewClient(&sdk.Implementation{Name: "native-keychain-test", Version: "1"}, nil)
		session, err := client.Connect(ctx, &sdk.CommandTransport{Command: cmd}, nil)
		require.NoError(t, err)
		t.Cleanup(func() { _ = session.Close() })
		return session
	}
	first, second := connect(), connect()
	type callResult struct {
		result *sdk.CallToolResult
		err    error
	}
	call := func(session *sdk.ClientSession, ch chan<- callResult) {
		got, err := session.CallTool(ctx, &sdk.CallToolParams{
			Name: shiftToolA, Arguments: map[string]string{testReadingID: "1"},
		})
		ch <- callResult{result: got, err: err}
	}
	ch := make(chan callResult, 2)
	go call(first, ch)
	go call(second, ch)
	for range 2 {
		got := <-ch
		require.NoError(t, got.err)
		require.True(t, got.result.IsError)
		require.IsType(t, map[string]any{}, got.result.StructuredContent)
		payload, _ := got.result.StructuredContent.(map[string]any)
		require.Equal(t, testPairingCode, payload[fieldCode])
	}
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/pair"))
	require.True(t, fixture.remember.Load())
	fixture.approved.Store(true)
	require.NoError(t, first.Close())
	require.Equal(t, "1", callShiftRead(t, second, shiftToolA, false)["id"])
	require.NoError(t, second.Close())
	restarted := connect()
	require.Equal(t, "1", callShiftRead(t, restarted, "get_b", false)["id"])
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/pair"))
	require.Equal(t, 2, fixture.count(shiftDevicePath+"/renew"))
}
