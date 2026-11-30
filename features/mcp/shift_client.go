package mcp

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

type shiftClient struct {
	paths []string
	store *shiftClientStore
	now   func() time.Time

	// Serialize credential changes across every configured gateway. Resource
	// requests run independently once they receive their path-specific token.
	mu          sync.Mutex
	loaded      bool
	denied      bool
	pending     gatewayPairing
	pendingSeed []byte
	saved       savedShift
	tokens      map[string]shiftClientToken
}

type shiftClientToken struct {
	value string
	until time.Time
}

func newShiftClient(g *gateway, paths []string, keychain shiftKeychain, stderr io.Writer) *shiftClient {
	paths = slices.Clone(paths)
	slices.Sort(paths)
	store := &shiftClientStore{keychain: keychain, account: shiftKeychainAccount(g.origin, paths), stderr: stderr}
	return &shiftClient{paths: paths, store: store, now: time.Now, tokens: make(map[string]shiftClientToken)}
}

func (s *shiftClient) credential(ctx context.Context, g *gateway) (string, *toolProblem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return "", gatewayUnavailable()
	}
	if !s.loaded {
		s.restore(g)
		s.loaded = true
	}
	if s.denied {
		return "", deniedShiftPairing()
	}
	if s.pending.DeviceSecret != "" {
		if problem := s.exchange(ctx, g); problem != nil {
			return "", problem
		}
	}
	if s.saved.ID == "" {
		return "", s.start(ctx, g, "authorization_required")
	}
	if !s.now().Before(s.saved.ExpiresAt) {
		return "", s.replace(ctx, g)
	}
	if s.saved.Granted&s.pathFlag(g.path) == 0 {
		return "", deniedShiftPath()
	}
	if token := s.tokens[g.path]; s.now().Before(token.until) {
		return token.value, nil
	}
	return s.renew(ctx, g)
}

func (s *shiftClient) restore(g *gateway) {
	record := s.store.load()
	if record.Pairing != nil {
		if s.now().Before(record.ExpiresAt) && validShiftPairing(g.origin, *record.Pairing) {
			s.pending, s.pendingSeed = *record.Pairing, record.Seed
		}
		return
	}
	if uint64(record.Granted) < uint64(1)<<len(s.paths) {
		s.saved = record
	}
}

func (s *shiftClient) start(ctx context.Context, g *gateway, reason string) *toolProblem {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		return gatewayUnavailable()
	}
	input := shiftPairInput{
		Paths: s.paths, PublicKey: base64.RawURLEncoding.EncodeToString(public), RememberClient: !s.store.memoryOnly.Load(),
	}
	var p gatewayPairing
	status, err := postShift(ctx, g, routePair, input, &p, nil)
	if err != nil || (status != http.StatusOK && status != http.StatusCreated) || !validShiftPairing(g.origin, p) {
		return gatewayUnavailable()
	}
	s.pending, s.pendingSeed = p, private.Seed()
	// Preserve the proof before consent. The operator may approve and restart
	// this process before this client has a chance to exchange the device secret.
	recoverUntil := s.now().Add(pairLifetime + shiftLifetime)
	s.store.save(savedShift{ExpiresAt: recoverUntil, Seed: s.pendingSeed, Pairing: &p})
	return p.instructions(reason)
}

func (s *shiftClient) exchange(ctx context.Context, g *gateway) *toolProblem {
	var out shiftExchangeOutput
	status, err := postShift(ctx, g, routeToken, shiftExchangeInput{DeviceSecret: s.pending.DeviceSecret}, &out, nil)
	if err != nil {
		return gatewayUnavailable()
	}
	switch status {
	case http.StatusAccepted:
		return s.pending.instructions("authorization_pending")
	case http.StatusForbidden:
		s.store.discardPairing(s.pending.DeviceSecret)
		s.clearPending()
		s.denied = true
		return deniedShiftPairing()
	case http.StatusGone:
		return s.replace(ctx, g)
	case http.StatusOK:
		now := s.now()
		granted := s.approvedPaths(out.Paths)
		if !validShiftOpaque(out.ShiftID) || !now.Before(out.ExpiresAt) || granted == 0 {
			return gatewayUnavailable()
		}
		// A server clock slightly ahead of the client must not break pairing.
		expires := minTime(out.ExpiresAt, now.Add(shiftLifetime))
		s.saved = savedShift{ID: out.ShiftID, ExpiresAt: expires, Seed: s.pendingSeed, Granted: granted}
		s.clearPending()
		s.store.save(s.saved)
		return nil
	default:
		return gatewayUnavailable()
	}
}

func (s *shiftClient) renew(ctx context.Context, g *gateway) (string, *toolProblem) {
	var challenge shiftChallengeOutput
	var problem string
	in := shiftChallengeInput{ShiftID: s.saved.ID, Path: g.path}
	status, err := postShift(ctx, g, "challenge", in, &challenge, &problem)
	if err != nil {
		return "", gatewayUnavailable()
	}
	if status != http.StatusOK {
		return "", s.renewFailure(ctx, g, status, problem)
	}
	if !validShiftOpaque(challenge.Challenge) {
		return "", gatewayUnavailable()
	}
	key := ed25519.NewKeyFromSeed(s.saved.Seed)
	signature := ed25519.Sign(key, shiftProof(g.origin.String(), s.saved.ID, g.path, challenge.Challenge))
	var out shiftRenewOutput
	request := shiftRenewInput{
		ShiftID: s.saved.ID, Path: g.path, Challenge: challenge.Challenge, Signature: base64.RawURLEncoding.EncodeToString(signature),
	}
	requestStarted := s.now()
	status, err = postShift(ctx, g, "renew", request, &out, &problem)
	if err != nil {
		return "", gatewayUnavailable()
	}
	if status != http.StatusOK {
		return "", s.renewFailure(ctx, g, status, problem)
	}
	now := s.now()
	if !now.Before(s.saved.ExpiresAt) {
		return "", s.replace(ctx, g)
	}
	if !validShiftOpaque(out.Token) || out.ExpiresIn <= 0 || out.ExpiresIn > int(grantLifetime.Seconds()) {
		return "", gatewayUnavailable()
	}
	until := minTime(requestStarted.Add(time.Duration(out.ExpiresIn)*time.Second), s.saved.ExpiresAt)
	if !now.Before(until) {
		return "", gatewayUnavailable()
	}
	s.tokens[g.path] = shiftClientToken{value: out.Token, until: until}
	return out.Token, nil
}

func (s *shiftClient) approvedPaths(paths []string) uint32 {
	var granted uint32
	for _, path := range paths {
		flag := s.pathFlag(path)
		if flag == 0 || granted&flag != 0 {
			return 0
		}
		granted |= flag
	}
	return granted
}

func (s *shiftClient) pathFlag(path string) uint32 {
	index, ok := slices.BinarySearch(s.paths, path)
	if !ok {
		return 0
	}
	return uint32(1) << index
}

func (s *shiftClient) renewFailure(ctx context.Context, g *gateway, status int, problem string) *toolProblem {
	switch status {
	case http.StatusForbidden:
		return deniedShiftPath()
	case http.StatusGone:
		return s.replace(ctx, g)
	case http.StatusConflict:
		if problem == problemBrowserRefreshRequired {
			return g.browserRefreshRequired()
		}
	}
	return gatewayUnavailable()
}

func (s *shiftClient) replace(ctx context.Context, g *gateway) *toolProblem {
	s.clearPending()
	s.saved = savedShift{}
	clear(s.tokens)
	return s.start(ctx, g, problemExpired)
}

func (s *shiftClient) clearPending() {
	s.pending, s.pendingSeed = gatewayPairing{}, nil
}

func (s *shiftClient) invalidate(path, rejected string) *toolProblem {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tokens[path].value == rejected {
		delete(s.tokens, path)
	}
	return &toolProblem{Error: problemExpired, Message: "The resource access token ended. Check the original request."}
}

func postShift(ctx context.Context, g *gateway, route string, in, out any, problem *string) (int, error) {
	return g.postPath(ctx, shiftDevicePath+"/"+route, "", in, out, problem)
}

func deniedShiftPairing() *toolProblem {
	return &toolProblem{
		Error:   problemDenied,
		Message: "The operator denied this shift request. Restart the MCP client to intentionally request access again.",
	}
}

func deniedShiftPath() *toolProblem {
	return &toolProblem{Error: problemDenied, Message: "Access to this resource in the current shift is denied."}
}

func validShiftPairing(origin *url.URL, p gatewayPairing) bool {
	return validShiftConsentURL(origin, p.VerificationURL) && codePattern.MatchString(p.Code) &&
		validShiftOpaque(p.DeviceSecret) && p.ExpiresIn > 0 && p.ExpiresIn <= int(pairLifetime.Seconds())
}

func validShiftConsentURL(origin *url.URL, raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.IsAbs() && u.User == nil && u.Opaque == "" && u.Path == shiftConsentPath &&
		u.RawPath == "" && u.RawQuery == "" && !u.ForceQuery && !strings.ContainsRune(raw, '#') &&
		canonicalShiftOrigin(u) == canonicalShiftOrigin(origin)
}

func validShiftOpaque(value string) bool {
	const size = 32
	if len(value) != base64.RawURLEncoding.EncodedLen(size) {
		return false
	}
	var decoded [size]byte
	n, err := base64.RawURLEncoding.Strict().Decode(decoded[:], []byte(value))
	return err == nil && n == size
}
