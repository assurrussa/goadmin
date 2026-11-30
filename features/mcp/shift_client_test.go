package mcp //nolint:testpackage // Exercise the stdio credential provider through its HTTP and keychain boundaries.

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

func TestShiftStdioSharesOnePairingAndRestoresOnRestart(t *testing.T) {
	fixture, origin := newShiftClientFixture(t)
	store := &testShiftKeychain{entries: make(map[string]string)}
	keychain := store.adapter()
	first := connectShiftStdio(t, origin, []string{"/b", "/a"}, &keychain, io.Discard)
	require.Zero(t, store.reads.Load(), "capability discovery must not open the keychain")
	tools, err := first.ListTools(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, tools.Tools, 2)
	need := callShiftRead(t, first, "get_a", true)
	require.Equal(t, "authorization_required", need[fieldError])
	require.Equal(t, origin+shiftConsentPath, need[fieldVerificationURL])
	require.Equal(t, testPairingCode, need[fieldCode])
	pending := callShiftRead(t, first, "get_b", true)
	require.Equal(t, "authorization_pending", pending[fieldError])
	require.Equal(t, need[fieldCode], pending[fieldCode])
	fixture.approved.Store(true)
	require.Equal(t, "1", callShiftRead(t, first, "get_b", false)["id"])
	require.Equal(t, "1", callShiftRead(t, first, "get_a", false)["id"])
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/pair"))
	require.Equal(t, 2, fixture.count(shiftDevicePath+"/token"))
	require.Equal(t, 2, fixture.count(shiftDevicePath+"/renew"))
	require.EqualValues(t, 2, store.writes.Load())
	for _, raw := range store.entries {
		var saved savedShift
		require.NoError(t, json.Unmarshal([]byte(raw), &saved))
		require.Len(t, saved.Seed, ed25519.SeedSize)
		require.Equal(t, shiftTestOpaque(1), saved.ID)
		require.EqualValues(t, 3, saved.Granted)
		for _, secret := range []string{shiftTestOpaque(2), shiftTestOpaque(3), shiftTestOpaque('a'), shiftTestOpaque('b')} {
			require.NotContains(t, raw, secret)
		}
	}
	require.NoError(t, first.Close())
	restarted := connectShiftStdio(t, origin+"/", []string{"/a", "/b"}, &keychain, io.Discard)
	require.Equal(t, "1", callShiftRead(t, restarted, "get_a", false)["id"])
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/pair"))
	require.Equal(t, 2, fixture.count(shiftDevicePath+"/token"))
	require.Equal(t, 3, fixture.count(shiftDevicePath+"/renew"), "a restarted process obtains its own bearer")
}

func TestShiftStdioResumesApprovalBeforeFirstExchange(t *testing.T) {
	fixture, origin := newShiftClientFixture(t)
	store := &testShiftKeychain{entries: make(map[string]string)}
	keychain := store.adapter()
	paths := []string{"/a", "/b"}
	first := connectShiftStdio(t, origin, paths, &keychain, io.Discard)
	callShiftRead(t, first, "get_a", true)
	fixture.approved.Store(true)
	require.NoError(t, first.Close())

	// The first client closed after approval, before any device exchange.
	restarted := connectShiftStdio(t, origin, paths, &keychain, io.Discard)
	require.Equal(t, "1", callShiftRead(t, restarted, "get_a", false)["id"])
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/pair"))
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/token"))
	require.EqualValues(t, 2, store.writes.Load())
}

func TestShiftStdioMemoryFallback(t *testing.T) {
	for _, getFails := range []bool{false, true} {
		name := "write"
		if getFails {
			name = "read"
		}
		t.Run(name, func(t *testing.T) {
			fixture, origin := newShiftClientFixture(t)
			var stderr bytes.Buffer
			const private = "private keychain provider detail"
			store := &testShiftKeychain{entries: make(map[string]string), setErr: errors.New(private)}
			if getFails {
				store.getErr = errors.New(private)
			}
			keychain := store.adapter()
			session := connectShiftStdio(t, origin, []string{"/b", "/a"}, &keychain, &stderr)
			need := callShiftRead(t, session, "get_a", true)
			require.Equal(t, !getFails, fixture.remember.Load())
			if getFails {
				require.Contains(t, need[routingKey], "credential_storage")
			}
			fixture.approved.Store(true)
			for _, tool := range []string{"get_a", "get_b"} {
				got := callShiftRead(t, session, tool, false)
				require.Equal(t, map[string]any{
					"version": float64(1), "next_action": map[string]any{stepKind: stepStop}, "credential_storage": shiftMemoryOnly,
				}, got[routingKey])
			}
			require.Equal(t, 1, strings.Count(stderr.String(), "OS keychain unavailable"))
			require.NotContains(t, stderr.String(), private)
			require.Empty(t, store.entries)
		})
	}
}

func TestShiftClientPathDenialAndOutageKeepSavedShift(t *testing.T) {
	fixture, origin := newShiftClientFixture(t)
	store := &testShiftKeychain{entries: make(map[string]string)}
	keychain := store.adapter()
	session := connectShiftStdio(t, origin, []string{"/a", "/b"}, &keychain, io.Discard)
	callShiftRead(t, session, "get_a", true)
	fixture.approved.Store(true)
	fixture.challengeA.Store(http.StatusServiceUnavailable)
	require.Equal(t, problemUnavailable, callShiftRead(t, session, "get_a", true)[fieldError])
	require.EqualValues(t, 2, store.writes.Load())
	fixture.challengeA.Store(http.StatusForbidden)
	require.Equal(t, problemDenied, callShiftRead(t, session, "get_a", true)[fieldError])
	require.Equal(t, "1", callShiftRead(t, session, "get_b", false)["id"])
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/pair"))
	require.Zero(t, fixture.count("/a/pair"))
	require.Zero(t, fixture.count("/a/get"))
	require.EqualValues(t, 2, store.writes.Load())
}

func TestShiftStdioRestoresOnlyApprovedSubset(t *testing.T) {
	fixture, origin := newShiftClientFixture(t)
	fixture.subset.Store(true)
	store := &testShiftKeychain{entries: make(map[string]string)}
	keychain := store.adapter()
	first := connectShiftStdio(t, origin, []string{"/a", "/b"}, &keychain, io.Discard)
	require.Equal(t, "authorization_required", callShiftRead(t, first, "get_a", true)[fieldError])
	fixture.approved.Store(true)
	require.Equal(t, problemDenied, callShiftRead(t, first, "get_a", true)[fieldError])
	require.Equal(t, "1", callShiftRead(t, first, "get_b", false)["id"])
	require.NoError(t, first.Close())
	restarted := connectShiftStdio(t, origin, []string{"/b", "/a"}, &keychain, io.Discard)
	require.Equal(t, problemDenied, callShiftRead(t, restarted, "get_a", true)[fieldError])
	require.Equal(t, "1", callShiftRead(t, restarted, "get_b", false)["id"])
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/pair"))
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/token"))
	require.Equal(t, 2, fixture.count(shiftDevicePath+"/challenge"))
	require.Zero(t, fixture.count("/a/get"))
}

func TestShiftClientReopensExpiredSubsetFromUnselectedPath(t *testing.T) {
	fixture, origin := newShiftClientFixture(t)
	store := &testShiftKeychain{entries: make(map[string]string)}
	g, err := newGateway(origin, "/a")
	require.NoError(t, err)
	client := newShiftClient(g, []string{"/a", "/b"}, store.adapter(), io.Discard)
	client.store.save(savedShift{
		ID: shiftTestOpaque(1), ExpiresAt: time.Now().Add(-time.Minute), Seed: make([]byte, ed25519.SeedSize), Granted: 2,
	})
	_, problem := client.credential(t.Context(), g)
	require.NotNil(t, problem)
	require.Equal(t, problemExpired, problem.Error)
	require.Equal(t, origin+shiftConsentPath, problem.VerificationURL)
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/pair"))
	require.Zero(t, fixture.count(shiftDevicePath+"/challenge"))
}

func TestShiftClientExchangesLateApprovalAndRenewsBeforeBearerExpiry(t *testing.T) {
	fixture, origin := newShiftClientFixture(t)
	store := &testShiftKeychain{entries: make(map[string]string)}
	g, err := newGateway(origin, "/a")
	require.NoError(t, err)
	client := newShiftClient(g, []string{"/a", "/b"}, store.adapter(), io.Discard)
	start := time.Now()
	var clock atomic.Int64
	client.now = func() time.Time { return start.Add(time.Duration(clock.Load())) }
	fixture.beforeRenew = func() { clock.Add(int64(10 * time.Second)) }
	_, problem := client.credential(t.Context(), g)
	require.NotNil(t, problem)
	require.Equal(t, "authorization_required", problem.Error)
	fixture.approved.Store(true)
	clock.Store(int64(pairLifetime + time.Second))
	bearer, problem := client.credential(t.Context(), g)
	require.Nil(t, problem)
	require.NotEmpty(t, bearer)
	require.Equal(t, start.Add(pairLifetime+61*time.Second), client.tokens[g.path].until)
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/pair"))
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/token"))
}

func TestShiftStdioRestartsPairingOnlyWhenServerReportsShiftEnded(t *testing.T) {
	fixture, origin := newShiftClientFixture(t)
	store := &testShiftKeychain{entries: make(map[string]string)}
	keychain := store.adapter()
	paths := []string{"/a", "/b"}
	first := connectShiftStdio(t, origin, paths, &keychain, io.Discard)
	callShiftRead(t, first, "get_a", true)
	fixture.approved.Store(true)
	callShiftRead(t, first, "get_a", false)
	require.NoError(t, first.Close())
	fixture.approved.Store(false)
	fixture.challengeA.Store(http.StatusServiceUnavailable)
	restarted := connectShiftStdio(t, origin, paths, &keychain, io.Discard)
	require.Equal(t, problemUnavailable, callShiftRead(t, restarted, "get_a", true)[fieldError])
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/pair"))
	require.EqualValues(t, 2, store.writes.Load())
	fixture.challengeA.Store(http.StatusGone)
	replacement := callShiftRead(t, restarted, "get_a", true)
	require.Equal(t, problemExpired, replacement[fieldError])
	require.Equal(t, origin+shiftConsentPath, replacement[fieldVerificationURL])
	require.Equal(t, "authorization_pending", callShiftRead(t, restarted, "get_b", true)[fieldError])
	require.EqualValues(t, 3, store.writes.Load())
	fixture.approved.Store(true)
	fixture.challengeA.Store(0)
	callShiftRead(t, restarted, "get_a", false)
	callShiftRead(t, restarted, "get_b", false)
	require.Equal(t, 2, fixture.count(shiftDevicePath+"/pair"))
	require.EqualValues(t, 4, store.writes.Load())
}

func TestShiftStdioDenialNeverPairsAnotherPath(t *testing.T) {
	fixture, origin := newShiftClientFixture(t)
	store := &testShiftKeychain{entries: make(map[string]string)}
	keychain := store.adapter()
	session := connectShiftStdio(t, origin, []string{"/a", "/b"}, &keychain, io.Discard)
	callShiftRead(t, session, "get_a", true)
	fixture.denied.Store(true)
	require.Equal(t, problemDenied, callShiftRead(t, session, "get_a", true)[fieldError])
	require.Equal(t, problemDenied, callShiftRead(t, session, "get_b", true)[fieldError])
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/pair"))
	require.Equal(t, 1, fixture.count(shiftDevicePath+"/token"))
	require.Empty(t, store.entries)
	require.NoError(t, session.Close())
	fixture.denied.Store(false)
	restarted := connectShiftStdio(t, origin, []string{"/a", "/b"}, &keychain, io.Discard)
	require.Equal(t, "authorization_required", callShiftRead(t, restarted, "get_a", true)[fieldError])
	require.Equal(t, 2, fixture.count(shiftDevicePath+"/pair"))
}

func TestShiftActionRecoveryPreservesUUIDAndNeverRepeatsProposal(t *testing.T) {
	fixture, origin := newShiftClientFixture(t)
	store := &testShiftKeychain{entries: make(map[string]string)}
	g, err := newGateway(origin, "/a")
	require.NoError(t, err)
	g.shift = newShiftClient(g, []string{"/b", "/a"}, store.adapter(), io.Discard)
	in := map[string]json.RawMessage{fieldRequestID: json.RawMessage(`"` + testActionUUID + `"`)}
	action := &actionDescription{Status: "archive_status"}
	recovery := toolRecovery{statusTool: action.Status, shift: g.shift}
	resume := routingStep{Kind: stepStatus, Tool: action.Status, RequestID: testActionUUID}
	_, first := g.actionCall(t.Context(), "propose", in, action)
	require.NotNil(t, first)
	require.Equal(t, "authorization_required", first.Error)
	fixture.approved.Store(true)
	_, lost := g.actionCall(t.Context(), "propose", in, action)
	require.NotNil(t, lost)
	require.Equal(t, "outcome_unknown", lost.Error)
	require.Equal(t, resume, recovery.steps(in, nil, lost).NextAction)
	fixture.challengeA.Store(http.StatusGone)
	rejected := g.shift.invalidate(g.path, shiftTestOpaque('a'))
	require.Equal(t, resume, recovery.steps(in, nil, rejected).NextAction)
	_, expired := g.actionCall(t.Context(), fieldStatus, in, action)
	require.NotNil(t, expired)
	require.Equal(t, problemExpired, expired.Error)
	steps := recovery.steps(in, nil, expired)
	require.Equal(t, routingStep{Kind: stepConnect, URL: origin + shiftConsentPath}, steps.NextAction)
	require.Equal(t, &resume, steps.Resume)
	fixture.challengeA.Store(0)
	value, problem := g.actionCall(t.Context(), fieldStatus, in, action)
	require.Nil(t, problem)
	require.Equal(t, map[string]any{fieldRequestID: testActionUUID, fieldStatus: actionDeclined}, value)
	require.Equal(t, 1, fixture.count("/a/propose"))
	require.Equal(t, 1, fixture.count("/a/status"))
	require.Equal(t, 2, fixture.count(shiftDevicePath+"/pair"))
}

func TestShiftKeychainScopesCanonicalOriginAndExactPathSet(t *testing.T) {
	account := func(origin string, paths ...string) string {
		t.Helper()
		g, err := newGateway(origin, paths[0])
		require.NoError(t, err)
		return newShiftClient(g, paths, shiftKeychain{}, io.Discard).store.account
	}
	base := account("https://example.test", "/a", "/b")
	require.Equal(t, base, account("https://EXAMPLE.test:443/", "/b", "/a"))
	require.NotEqual(t, base, account("https://example.test:444", "/a", "/b"))
	require.NotEqual(t, base, account("https://example.test", "/a"))
	require.NotEqual(t, base, account("https://example.test", "/a", "/b/c"))
}

func TestShiftConsentURLRejectsUntrustedLocation(t *testing.T) {
	origin, err := adminOrigin("https://example.test")
	require.NoError(t, err)
	require.True(t, validShiftConsentURL(origin, "https://EXAMPLE.test:443"+shiftConsentPath))
	for _, invalid := range []string{
		"https://elsewhere.test" + shiftConsentPath,
		"http://example.test" + shiftConsentPath,
		"https://example.test@elsewhere.test" + shiftConsentPath,
		"https://elsewhere.test@example.test" + shiftConsentPath,
		"https://example.test" + shiftConsentPath + "?redirect=https://elsewhere.test",
		"https://example.test" + shiftConsentPath + "?",
		"https://example.test" + shiftConsentPath + "#",
		"https://example.test" + shiftConsentPath + "/",
		"https://example.test/agent-connections/%73hift",
		shiftConsentPath,
	} {
		require.False(t, validShiftConsentURL(origin, invalid), invalid)
	}
}

type testShiftKeychain struct {
	mu      sync.Mutex
	entries map[string]string
	getErr  error
	setErr  error
	reads   atomic.Int32
	writes  atomic.Int32
}

func (s *testShiftKeychain) adapter() shiftKeychain {
	return shiftKeychain{
		get: func(service, account string) (string, error) {
			s.reads.Add(1)
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.getErr != nil {
				return "", s.getErr
			}
			value, ok := s.entries[service+account]
			if !ok {
				return "", keyring.ErrNotFound
			}
			return value, nil
		},
		set: func(service, account, value string) error {
			s.writes.Add(1)
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.setErr != nil {
				return s.setErr
			}
			s.entries[service+account] = value
			return nil
		},
		remove: func(service, account string) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			delete(s.entries, service+account)
			return nil
		},
	}
}

type shiftClientFixture struct {
	t           *testing.T
	approved    atomic.Bool
	denied      atomic.Bool
	remember    atomic.Bool
	subset      atomic.Bool
	challengeA  atomic.Int32
	beforeRenew func()
	mu          sync.Mutex
	calls       map[string]int
	public      ed25519.PublicKey
}

func newShiftClientFixture(t *testing.T) (*shiftClientFixture, string) {
	t.Helper()
	f := &shiftClientFixture{t: t, calls: make(map[string]int)}
	server := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(server.Close)
	return f, server.URL
}

func (f *shiftClientFixture) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[path]
}

func (f *shiftClientFixture) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[r.URL.Path]++
	if route, ok := strings.CutPrefix(r.URL.Path, shiftDevicePath+"/"); ok {
		f.device(w, r, route)
		return
	}
	resource, route, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if route == "describe" {
		d := testResource().description()
		d.ShiftVersion, d.Search, d.Detail.ToolName = shiftVersion, nil, "get_"+resource
		assert.NoError(f.t, json.NewEncoder(w).Encode(d))
		return
	}
	if len(resource) != 1 {
		f.t.Errorf("unexpected fixture path %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	assert.Equal(f.t, "Bearer "+shiftTestOpaque(resource[0]), r.Header.Get("Authorization"))
	switch route {
	case "get":
		assert.NoError(f.t, json.NewEncoder(w).Encode(map[string]string{"id": "1", testGroupField: "2", testTitleField: "Item"}))
	case "propose", fieldStatus:
		var input map[string]string
		assert.NoError(f.t, json.NewDecoder(r.Body).Decode(&input))
		assert.Equal(f.t, testActionUUID, input[fieldRequestID])
		if route == "propose" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		assert.NoError(f.t, json.NewEncoder(w).Encode(map[string]string{fieldRequestID: testActionUUID, fieldStatus: actionDeclined}))
	default:
		f.t.Errorf("unexpected fixture route %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *shiftClientFixture) device(w http.ResponseWriter, r *http.Request, route string) {
	assert.Empty(f.t, r.Header.Get("Authorization"))
	origin := "http://" + r.Host
	paths := []string{"/a", "/b"}
	switch route {
	case routePair:
		var input shiftPairInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			f.t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		assert.Equal(f.t, paths, input.Paths)
		f.remember.Store(input.RememberClient)
		public, err := base64.RawURLEncoding.DecodeString(input.PublicKey)
		if err != nil || len(public) != ed25519.PublicKeySize {
			f.t.Error("invalid public key in fixture request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.public = public
		assert.NoError(f.t, json.NewEncoder(w).Encode(gatewayPairing{
			Code: testPairingCode, DeviceSecret: shiftTestOpaque(2), VerificationURL: origin + shiftConsentPath, ExpiresIn: 60,
		}))
	case routeToken:
		var input shiftExchangeInput
		assert.NoError(f.t, json.NewDecoder(r.Body).Decode(&input))
		assert.Equal(f.t, shiftTestOpaque(2), input.DeviceSecret)
		if f.denied.Load() {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if !f.approved.Load() {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if f.subset.Load() {
			paths = paths[1:]
		}
		assert.NoError(f.t, json.NewEncoder(w).Encode(shiftExchangeOutput{
			ShiftID: shiftTestOpaque(1), ExpiresAt: time.Now().Add(time.Hour), Paths: paths,
		}))
	case "challenge":
		var input shiftChallengeInput
		assert.NoError(f.t, json.NewDecoder(r.Body).Decode(&input))
		assert.Equal(f.t, shiftTestOpaque(1), input.ShiftID)
		assert.Contains(f.t, paths, input.Path)
		if mode := f.challengeA.Load(); input.Path == "/a" && mode != 0 {
			w.WriteHeader(int(mode))
			return
		}
		assert.NoError(f.t, json.NewEncoder(w).Encode(shiftChallengeOutput{Challenge: shiftTestOpaque(3)}))
	case "renew":
		var input shiftRenewInput
		assert.NoError(f.t, json.NewDecoder(r.Body).Decode(&input))
		assert.Equal(f.t, shiftTestOpaque(1), input.ShiftID)
		assert.Equal(f.t, shiftTestOpaque(3), input.Challenge)
		if !assert.Contains(f.t, paths, input.Path) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		signature, err := base64.RawURLEncoding.DecodeString(input.Signature)
		if err != nil || !ed25519.Verify(f.public, shiftProof(origin, input.ShiftID, input.Path, input.Challenge), signature) {
			f.t.Error("invalid shift proof in fixture request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if f.beforeRenew != nil {
			f.beforeRenew()
		}
		if err := json.NewEncoder(w).Encode(shiftRenewOutput{Token: shiftTestOpaque(input.Path[1]), ExpiresIn: 60}); err != nil {
			f.t.Error(err)
		}
	default:
		f.t.Errorf("unexpected device route %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

func shiftTestOpaque(marker byte) string {
	return base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{marker}, 32))
}

func connectShiftStdio(
	t *testing.T, origin string, paths []string, keychain *shiftKeychain, stderr io.Writer,
) *sdk.ClientSession {
	t.Helper()
	srv, err := stdioServerWithKeychain(t.Context(), StdioConfig{Origin: origin, ResourcePaths: paths}, keychain, stderr)
	require.NoError(t, err)
	serverSide, clientSide := sdk.NewInMemoryTransports()
	serverSession, err := srv.Connect(t.Context(), serverSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), clientSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func callShiftRead(t *testing.T, session *sdk.ClientSession, tool string, wantError bool) map[string]any {
	t.Helper()
	res, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: tool, Arguments: map[string]string{testReadingID: "1"}})
	require.NoError(t, err)
	require.Equal(t, wantError, res.IsError)
	encoded, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	require.Len(t, res.Content, 1)
	content, ok := res.Content[0].(*sdk.TextContent)
	require.True(t, ok)
	require.JSONEq(t, string(encoded), content.Text)
	for _, marker := range []byte{1, 2, 3, 'a', 'b'} {
		secret := shiftTestOpaque(marker)
		require.NotContains(t, content.Text, secret)
	}
	payload, ok := res.StructuredContent.(map[string]any)
	require.True(t, ok)
	return payload
}
