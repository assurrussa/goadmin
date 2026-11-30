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

const problemAuthorizationRequired = "authorization_required"

type shiftClient struct {
	paths []string
	store *shiftClientStore
	now   func() time.Time

	// Serialize credential changes across every configured gateway. Resource
	// requests run independently once they receive their path-specific token.
	mu              sync.Mutex
	denied          bool
	pending         gatewayPairing
	pendingSeed     []byte
	rememberPending bool
	staleRecord     string
	saved           savedShift
	tokens          map[string]shiftClientToken
}

type shiftClientToken struct {
	value string
	until time.Time
}

func newShiftClient(g *gateway, paths []string, keychain shiftKeychain, stderr io.Writer) *shiftClient {
	paths = slices.Clone(paths)
	slices.Sort(paths)
	store := &shiftClientStore{
		keychain: keychain, account: shiftKeychainAccount(g.origin, paths), stderr: stderr, timeout: shiftKeychainTimeout,
	}
	return &shiftClient{paths: paths, store: store, now: time.Now, tokens: make(map[string]shiftClientToken)}
}

func (s *shiftClient) credential(ctx context.Context, g *gateway) (string, *toolProblem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ctx.Err() == nil {
		switch {
		case s.denied:
			return "", deniedShiftPairing()
		case s.pending.DeviceSecret != "":
			if problem := s.exchange(ctx, g); problem != nil {
				return "", problem
			}
		case s.saved.ID == "":
			reason := problemAuthorizationRequired
			if s.staleRecord != "" {
				reason = problemExpired
			}
			if problem := s.start(ctx, g, reason); problem != nil {
				return "", problem
			}
		case !s.now().Before(s.saved.ExpiresAt):
			s.replace()
		default:
			if token := s.tokens[g.path]; s.now().Before(token.until) {
				return token.value, nil
			}
			token, problem := s.renew(ctx, g)
			if token != "" || problem != nil {
				return token, problem
			}
		}
	}
	return "", gatewayUnavailable()
}

func (s *shiftClient) restore(g *gateway, record savedShift) bool {
	if !s.now().Before(record.ExpiresAt) {
		return false
	}
	if record.Pairing != nil {
		if !validShiftPairing(g.origin, *record.Pairing) {
			return false
		}
		s.pending, s.pendingSeed = *record.Pairing, record.Seed
		s.rememberPending = true
		return true
	}
	if record.ID != "" && uint64(record.Granted) < uint64(1)<<len(s.paths) {
		s.saved = record
		return true
	}
	return false
}

func (s *shiftClient) start(ctx context.Context, g *gateway, reason string) *toolProblem {
	record, err := s.store.open(ctx)
	if err != nil {
		return gatewayUnavailable()
	}
	defer record.close()
	current := record.load(ctx)
	if ctx.Err() != nil {
		return gatewayUnavailable()
	}
	if reason == problemAuthorizationRequired && current.identity() != "" && !s.now().Before(current.ExpiresAt) {
		reason = problemExpired
	}
	if current.identity() != s.staleRecord && s.restore(g, current) {
		return nil
	}
	if problem := s.createPair(ctx, g, record); problem != nil {
		return problem
	}
	record.close()
	return s.pairInstructions(ctx, g, reason)
}

func (s *shiftClient) createPair(ctx context.Context, g *gateway, record *shiftRecord) *toolProblem {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		return gatewayUnavailable()
	}
	input := shiftPairInput{
		Paths: s.paths, PublicKey: base64.RawURLEncoding.EncodeToString(public),
	}
	var p gatewayPairing
	status, err := postShift(ctx, g, routePair, input, &p, nil)
	if err != nil || (status != http.StatusOK && status != http.StatusCreated) || !validShiftPairing(g.origin, p) {
		return gatewayUnavailable()
	}
	s.pending, s.pendingSeed, s.staleRecord = p, private.Seed(), ""
	// Preserve the proof before consent. The operator may approve and restart
	// this process before this client has a chance to exchange the device secret.
	recoverUntil := s.now().Add(pairLifetime + shiftLifetime)
	value := savedShift{ExpiresAt: recoverUntil, Seed: s.pendingSeed, Pairing: &p}
	s.rememberPending = record.save(context.WithoutCancel(ctx), value)
	return nil
}

func (s *shiftClient) pairInstructions(ctx context.Context, g *gateway, reason string) *toolProblem {
	if s.rememberPending {
		input := shiftExchangeInput{DeviceSecret: s.pending.DeviceSecret}
		status, err := postShift(ctx, g, "remember", input, nil, nil)
		if err != nil && status != http.StatusNotFound {
			return s.pending.instructions(reason)
		}
		switch status {
		case http.StatusNoContent, http.StatusNotFound:
			// Older v1 servers have no acknowledgement route.
			s.rememberPending = false
		case http.StatusGone:
			s.replace()
			return nil
		}
	}
	return s.pending.instructions(reason)
}

func (s *shiftClient) exchange(ctx context.Context, g *gateway) *toolProblem {
	var out shiftExchangeOutput
	status, err := postShift(ctx, g, routeToken, shiftExchangeInput{DeviceSecret: s.pending.DeviceSecret}, &out, nil)
	if err != nil {
		return gatewayUnavailable()
	}
	switch status {
	case http.StatusAccepted:
		return s.pairInstructions(ctx, g, "authorization_pending")
	case http.StatusForbidden:
		// Keep the recorded denial even if the caller stops waiting for the tool.
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), shiftKeychainTimeout)
		s.finishPair(cleanup, savedShift{})
		cancel()
		s.clearPending()
		s.denied = true
		return deniedShiftPairing()
	case http.StatusGone:
		s.replace()
		return nil
	case http.StatusOK:
		now := s.now()
		granted := s.approvedPaths(out.Paths)
		if !validShiftOpaque(out.ShiftID) || !now.Before(out.ExpiresAt) || granted == 0 {
			return gatewayUnavailable()
		}
		// A server clock slightly ahead of the client must not break pairing.
		expires := minTime(out.ExpiresAt, now.Add(shiftLifetime))
		s.saved = savedShift{ID: out.ShiftID, ExpiresAt: expires, Seed: s.pendingSeed, Granted: granted}
		s.finishPair(ctx, s.saved)
		s.clearPending()
		return nil
	default:
		return gatewayUnavailable()
	}
}

func (s *shiftClient) finishPair(ctx context.Context, next savedShift) {
	record, err := s.store.open(ctx)
	if err != nil {
		// The persisted pending entry can still recover the server decision.
		return
	}
	defer record.close()
	current := record.load(ctx)
	if current.Pairing == nil || current.Pairing.DeviceSecret != s.pending.DeviceSecret {
		return
	}
	if next.ID == "" {
		record.discard(ctx, current, s.pending.DeviceSecret)
		return
	}
	record.save(ctx, next)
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
		return "", s.renewFailure(g, status, problem)
	}
	if s.saved.Granted&s.pathFlag(g.path) == 0 {
		return "", deniedShiftPath()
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
		return "", s.renewFailure(g, status, problem)
	}
	now := s.now()
	if !now.Before(s.saved.ExpiresAt) {
		s.replace()
		return "", nil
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

func (s *shiftClient) renewFailure(g *gateway, status int, problem string) *toolProblem {
	switch status {
	case http.StatusForbidden:
		return deniedShiftPath()
	case http.StatusGone:
		s.replace()
		return nil
	case http.StatusConflict:
		if problem == problemBrowserRefreshRequired {
			return g.browserRefreshRequired()
		}
	}
	return gatewayUnavailable()
}

func (s *shiftClient) replace() {
	s.staleRecord = s.saved.ID
	if s.pending.DeviceSecret != "" {
		s.staleRecord = s.pending.DeviceSecret
	}
	s.clearPending()
	s.saved = savedShift{}
	clear(s.tokens)
}

func (s *shiftClient) clearPending() {
	s.pending, s.pendingSeed = gatewayPairing{}, nil
	s.rememberPending = false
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
