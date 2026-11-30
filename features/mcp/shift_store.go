package mcp

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/assurrussa/goadmin/host"
)

const (
	shiftMaxPaths        = 32
	shiftChallengeTTL    = time.Minute
	shiftMaxChallenges   = 4
	shiftMaxAccessTokens = 2
	shiftMaxRecords      = 4 * maxAgentRequests
	shiftCleanupBackoff  = time.Second
	shiftSecretSize      = 32
	shiftPending         = "pending"
	shiftApproved        = "approved"
	shiftDenied          = "denied"
)

type shiftOwner struct {
	actor   host.Actor
	browser string
}

type shiftConsent struct {
	id       string
	paths    []string
	remember bool
	expires  time.Time
}

type shiftPairing struct {
	shiftConsent
	exchange [32]byte
	code     string
	source   netip.Addr
	key      ed25519.PublicKey
	owner    shiftOwner
	eligible []string
}

type shiftDenial struct {
	id      string
	owner   shiftOwner
	paths   []string
	expires time.Time
}

type workShift struct {
	id        string
	consentID string
	exchange  [32]byte
	owner     shiftOwner
	expires   time.Time
	key       ed25519.PublicKey
	paths     []string
	grants    map[string]*shiftGrant
	remaining int
	ended     bool
	// Device-observed expiry uses the renewal endpoints to retry durable action
	// cleanup. Native logout already performs cleanup through the login fence.
	deviceEnded  bool
	cleaning     bool
	retryCleanup time.Time
}

type shiftGrant struct {
	id         string
	binding    host.ReadSessionBinding
	confirmed  bool
	operation  OperationDescriptor
	revoked    bool
	cleanup    bool
	challenges map[[32]byte]time.Time
	tokens     [][32]byte
}

func (g *shiftGrant) isAction() bool {
	return g.confirmed || g.operation.Policy == PolicyDelegated
}

type shiftAccess struct {
	shift   *workShift
	path    string
	expires time.Time
}

type shiftRenewal struct {
	operation OperationDescriptor
	owner     shiftOwner
	binding   host.ReadSessionBinding
	grantID   string
}

type shiftRetirement struct {
	path  string
	grant actionGrant
}

type shiftDecision struct {
	Status    string     `json:"status"`
	Paths     []string   `json:"paths"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"` //nolint:tagliatelle // Browser consent protocol.
}

// The host owns the lifetime of this registry and the sealed session bindings.
// Network, browser-session and database operations never run under its lock.
type shiftStore struct {
	mu        sync.Mutex
	origin    string
	now       func() time.Time
	pairs     map[[32]byte]*shiftPairing
	denials   map[[32]byte]shiftDenial
	shifts    map[string]*workShift
	consents  map[string]*workShift
	exchanges map[[32]byte]*workShift
	tokens    map[[32]byte]shiftAccess
}

func newShiftStore(origin string) *shiftStore {
	return &shiftStore{
		origin: origin, now: time.Now, pairs: make(map[[32]byte]*shiftPairing),
		denials: make(map[[32]byte]shiftDenial),
		shifts:  make(map[string]*workShift), consents: make(map[string]*workShift),
		exchanges: make(map[[32]byte]*workShift), tokens: make(map[[32]byte]shiftAccess),
	}
}

func newShiftSecret() string {
	var raw [shiftSecretSize]byte
	_, _ = rand.Read(raw[:]) // Go's crypto/rand fills the buffer or terminates the process.
	return base64.RawURLEncoding.EncodeToString(raw[:])
}

func shiftDecode(raw string, size int) ([]byte, bool) {
	if len(raw) != base64.RawURLEncoding.EncodedLen(size) {
		return nil, false
	}
	value, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	return value, err == nil && len(value) == size
}

func (s *shiftStore) prune(now time.Time) {
	for key, p := range s.pairs {
		if !now.Before(p.expires) {
			delete(s.pairs, key)
		}
	}
	for key, denial := range s.denials {
		if !now.Before(denial.expires) {
			delete(s.denials, key)
		}
	}
	for id, shift := range s.shifts {
		if !now.Before(shift.expires) {
			for _, grant := range shift.grants {
				s.clearTokens(grant)
			}
			s.dropApproval(shift)
			delete(s.shifts, id)
		}
	}
}

func (s *shiftStore) dropApproval(shift *workShift) {
	delete(s.consents, shift.consentID)
	delete(s.exchanges, shift.exchange)
}

func (s *workShift) hasCleanup() bool {
	for _, grant := range s.grants {
		if grant.cleanup {
			return true
		}
	}
	return false
}

func (s *shiftStore) clearTokens(grant *shiftGrant) {
	for _, token := range grant.tokens {
		delete(s.tokens, token)
	}
	grant.tokens = nil
}

func (s *shiftStore) start(
	source netip.Addr, paths []string, key ed25519.PublicKey, remember bool,
) (code, secret string, ok bool) {
	if !source.IsValid() {
		return "", "", false
	}
	source = source.Unmap()
	if source.Is6() {
		source = netip.PrefixFrom(source, 64).Masked().Addr()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.prune(now)
	if len(s.pairs) >= maxAgentRequests {
		return "", "", false
	}
	pending := 0
	for _, pair := range s.pairs {
		if pair.source == source {
			pending++
		}
	}
	if pending >= maxPendingPerSource {
		return "", "", false
	}
	for code == "" || s.byCode(code) != nil {
		raw := rand.Text()[:10]
		code = raw[:5] + "-" + raw[5:]
	}
	secret = newShiftSecret()
	exchange := secretKey(secret)
	s.pairs[exchange] = &shiftPairing{
		shiftConsent: shiftConsent{
			id: newShiftSecret(), paths: slices.Clone(paths), remember: remember, expires: now.Add(pairLifetime),
		},
		exchange: exchange, code: code, source: source, key: slices.Clone(key),
	}
	return code, secret, true
}

func (s *shiftStore) markRemembered(secret string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(s.now())
	key := secretKey(secret)
	if pair := s.pairs[key]; pair != nil {
		pair.remember = true
		return true
	}
	return s.exchanges[key] != nil || s.denials[key].id != ""
}

func (s *shiftStore) byCode(code string) *shiftPairing {
	for _, pair := range s.pairs {
		if pair.code == code {
			return pair
		}
	}
	return nil
}

func (s *shiftStore) ownedConsent(id string, owner shiftOwner) *shiftPairing {
	pair := s.byConsentID(id)
	if pair == nil || pair.owner != owner {
		return nil
	}
	return pair
}

func (s *shiftStore) byConsentID(id string) *shiftPairing {
	for _, pair := range s.pairs {
		if pair.id == id {
			return pair
		}
	}
	return nil
}

func (s *shiftStore) requested(code string, owner shiftOwner) (shiftConsent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(s.now())
	pair := s.byCode(code)
	if !pair.canVerify(owner) {
		return shiftConsent{}, false
	}
	return pair.shiftConsent, true
}

func (s *shiftStore) verify(id string, owner shiftOwner, eligible []string) (shiftConsent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(s.now())
	pair := s.byConsentID(id)
	if !pair.canVerify(owner) {
		return shiftConsent{}, false
	}
	// Keep a verified request available for denial when the browser has lost
	// all eligible resources. An empty selection cannot start a consent.
	if (len(eligible) == 0 && pair.owner != owner) || len(eligible) > len(pair.paths) {
		return shiftConsent{}, false
	}
	for _, path := range eligible {
		if !slices.Contains(pair.paths, path) {
			return shiftConsent{}, false
		}
	}
	pair.owner, pair.eligible = owner, slices.Clone(eligible)
	return pair.browserConsent(), true
}

func (p *shiftPairing) browserConsent() shiftConsent {
	consent := p.shiftConsent
	consent.paths = p.eligible
	return consent
}

func (p *shiftPairing) canVerify(owner shiftOwner) bool {
	return p != nil && (p.owner == (shiftOwner{}) || p.owner == owner)
}

// checkApproval answers a repeated approval from its committed result. A new
// approval must obtain fresh bindings and recheck the deadline at commit.
func (s *shiftStore) checkApproval(id string, owner shiftOwner, paths []string) (shiftDecision, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(s.now())
	if shift := s.consents[id]; shift != nil {
		return shift.approval(owner, paths)
	}
	pair := s.ownedConsent(id, owner)
	if pair == nil {
		return shiftDecision{}, http.StatusNotFound
	}
	if !pair.allows(paths) {
		return shiftDecision{}, http.StatusConflict
	}
	return shiftDecision{}, http.StatusAccepted
}

func (s *shiftStore) approve(id string, owner shiftOwner, grants map[string]*shiftGrant) (shiftDecision, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.prune(now)
	paths := slices.Sorted(maps.Keys(grants))
	if shift := s.consents[id]; shift != nil {
		return shift.approval(owner, paths)
	}
	pair := s.ownedConsent(id, owner)
	if pair == nil {
		return shiftDecision{}, http.StatusNotFound
	}
	if !pair.allows(paths) {
		return shiftDecision{}, http.StatusConflict
	}
	for _, grant := range grants {
		if grant == nil {
			return shiftDecision{}, http.StatusConflict
		}
	}
	if !s.reserveShiftCapacity() {
		return shiftDecision{}, http.StatusTooManyRequests
	}
	for _, grant := range grants {
		grant.id = newShiftSecret()
	}
	shift := &workShift{
		id: newShiftSecret(), consentID: id, exchange: pair.exchange, owner: owner, expires: now.Add(shiftLifetime),
		key: pair.key, paths: paths, grants: grants, remaining: len(paths),
	}
	delete(s.pairs, pair.exchange)
	s.shifts[shift.id] = shift
	s.consents[id] = shift
	s.exchanges[shift.exchange] = shift
	return shift.decision(), http.StatusOK
}

func (s *shiftStore) reserveShiftCapacity() bool {
	atRecordLimit := len(s.shifts) >= shiftMaxRecords
	var oldest *workShift
	active := 0
	for _, shift := range s.shifts {
		if shift.remaining > 0 {
			active++
			continue
		}
		if atRecordLimit && !shift.hasCleanup() && (oldest == nil || shift.olderThan(oldest)) {
			oldest = shift
		}
	}
	if active >= maxAgentRequests {
		return false
	}
	if atRecordLimit {
		if oldest == nil {
			return false
		}
		// Only discard inert scoped denials under retention pressure. Any
		// group with a live sibling or an outstanding cleanup remains intact.
		s.dropApproval(oldest)
		delete(s.shifts, oldest.id)
	}
	return true
}

func (s *workShift) olderThan(other *workShift) bool {
	return s.expires.Before(other.expires) || (s.expires.Equal(other.expires) && s.id < other.id)
}

func (p *shiftPairing) allows(paths []string) bool {
	if len(paths) == 0 || len(paths) > len(p.eligible) {
		return false
	}
	for _, path := range paths {
		if !slices.Contains(p.eligible, path) {
			return false
		}
	}
	return true
}

func (s *shiftStore) deny(id string, owner shiftOwner) (shiftDecision, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.prune(now)
	if shift := s.consents[id]; shift != nil && shift.owner == owner {
		return shiftDecision{}, http.StatusConflict
	}
	if out, ok := s.deniedConsent(id, owner); ok {
		return out, http.StatusOK
	}
	pair := s.ownedConsent(id, owner)
	if pair == nil {
		return shiftDecision{}, http.StatusNotFound
	}
	if len(s.denials) >= maxAgentRequests {
		s.evictOldestDenial()
	}
	// A saved device exchange can be recovered until the latest possible
	// approved shift would expire. Preserve a denial over that same window.
	s.denials[pair.exchange] = shiftDenial{
		id: id, owner: owner, paths: pair.eligible, expires: pair.expires.Add(shiftLifetime),
	}
	delete(s.pairs, pair.exchange)
	return shiftDecision{Status: shiftDenied, Paths: pair.eligible}, http.StatusOK
}

func (s *shiftStore) evictOldestDenial() {
	var oldest shiftDenial
	var key [32]byte
	for candidate, denial := range s.denials {
		if oldest.id == "" || denial.expires.Before(oldest.expires) ||
			(denial.expires.Equal(oldest.expires) && denial.id < oldest.id) {
			key, oldest = candidate, denial
		}
	}
	delete(s.denials, key)
}

func (s *shiftStore) deniedConsent(id string, owner shiftOwner) (shiftDecision, bool) {
	for _, denial := range s.denials {
		if denial.id == id && denial.owner == owner {
			return shiftDecision{Status: shiftDenied, Paths: denial.paths}, true
		}
	}
	return shiftDecision{}, false
}

func (s *shiftStore) status(id string, owner shiftOwner) (shiftDecision, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(s.now())
	if shift := s.consents[id]; shift != nil && shift.owner == owner {
		return shift.decision(), true
	}
	pair := s.ownedConsent(id, owner)
	if pair == nil {
		return s.deniedConsent(id, owner)
	}
	return shiftDecision{Status: shiftPending, Paths: pair.eligible}, true
}

func (s *workShift) approval(owner shiftOwner, paths []string) (shiftDecision, int) {
	if s.owner != owner {
		return shiftDecision{}, http.StatusNotFound
	}
	if !slices.Equal(s.paths, paths) {
		return shiftDecision{}, http.StatusConflict
	}
	return s.decision(), http.StatusOK
}

func (s *workShift) decision() shiftDecision {
	return shiftDecision{Status: shiftApproved, Paths: s.activePaths(), ExpiresAt: &s.expires}
}

func (s *shiftStore) exchange(secret string) (shiftExchangeOutput, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(s.now())
	key := secretKey(secret)
	if shift := s.exchanges[key]; shift != nil {
		return shiftExchangeOutput{ShiftID: shift.id, ExpiresAt: shift.expires, Paths: shift.paths}, http.StatusOK
	}
	if _, denied := s.denials[key]; denied {
		return shiftExchangeOutput{}, http.StatusForbidden
	}
	if s.pairs[key] != nil {
		return shiftExchangeOutput{}, http.StatusAccepted
	}
	return shiftExchangeOutput{}, http.StatusGone
}

func (s *workShift) activePaths() []string {
	paths := make([]string, 0, len(s.paths))
	for _, path := range s.paths {
		if !s.grants[path].revoked {
			paths = append(paths, path)
		}
	}
	return paths
}

func (s *shiftStore) scope(now time.Time, shiftID, path string) (*workShift, *shiftGrant, int) {
	shift := s.shifts[shiftID]
	if shift == nil || shift.ended || !now.Before(shift.expires) {
		return nil, nil, http.StatusGone
	}
	grant := shift.grants[path]
	if grant == nil || grant.revoked {
		return nil, nil, http.StatusForbidden
	}
	return shift, grant, http.StatusOK
}

func (s *shiftStore) challenge(input shiftChallengeInput) (string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.prune(now)
	_, grant, status := s.scope(now, input.ShiftID, input.Path)
	if status != http.StatusOK {
		return "", status
	}
	for k, expires := range grant.challenges {
		if !now.Before(expires) {
			delete(grant.challenges, k)
		}
	}
	if len(grant.challenges) >= shiftMaxChallenges {
		return "", http.StatusTooManyRequests
	}
	if grant.challenges == nil {
		grant.challenges = make(map[[32]byte]time.Time)
	}
	value := newShiftSecret()
	grant.challenges[secretKey(value)] = now.Add(shiftChallengeTTL)
	return value, http.StatusOK
}

func (s *shiftStore) authorizeRenewal(input shiftRenewInput, signature []byte) (shiftRenewal, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	shift, grant, status := s.scope(now, input.ShiftID, input.Path)
	if status != http.StatusOK {
		return shiftRenewal{}, status
	}
	key := secretKey(input.Challenge)
	if expires := grant.challenges[key]; !now.Before(expires) {
		return shiftRenewal{}, http.StatusConflict
	}
	if !ed25519.Verify(shift.key, shiftProof(s.origin, input.ShiftID, input.Path, input.Challenge), signature) {
		return shiftRenewal{}, http.StatusForbidden
	}
	delete(grant.challenges, key)
	return shiftRenewal{owner: shift.owner, binding: grant.binding, grantID: grant.id, operation: grant.operation}, http.StatusOK
}

func (s *shiftStore) endRenewal(input shiftRenewInput, authorized shiftRenewal) int {
	return s.endObservedLogin(input.ShiftID, input.Path, authorized.grantID, authorized.owner)
}

// The caller has checked the canonical login using a verified grant. Validate
// that exact grant even if a concurrent request has since revoked its path.
func (s *shiftStore) endObservedLogin(shiftID, path, id string, owner shiftOwner) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	shift := s.shifts[shiftID]
	if shift == nil || !s.now().Before(shift.expires) {
		return http.StatusGone
	}
	grant := shift.grants[path]
	if shift.owner != owner || grant == nil || grant.id != id {
		return http.StatusForbidden
	}
	if shift.ended {
		return http.StatusGone
	}
	// Every grant in the shift pins the same verified browser login.
	shift.deviceEnded = true
	s.endShift(shift)
	return http.StatusGone
}

// An opaque shift ID can retry disposal of its own, already-unusable grants.
// Never hold the store lock across action persistence.
func (s *shiftStore) beginDeviceCleanup(shiftID, path string) ([]shiftRetirement, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	shift := s.shifts[shiftID]
	now := s.now()
	if shift == nil || !shift.deviceEnded || !now.Before(shift.expires) || shift.grants[path] == nil {
		return nil, false
	}
	if shift.cleaning || now.Before(shift.retryCleanup) {
		return nil, true
	}
	var retired []shiftRetirement
	for _, path := range shift.paths {
		grant := shift.grants[path]
		if grant.cleanup {
			retired = append(retired, shiftRetirement{path: path, grant: shift.actionGrant(grant)})
		}
	}
	shift.cleaning = len(retired) != 0
	return retired, shift.cleaning
}

func (s *shiftStore) finishDeviceCleanup(shiftID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if shift := s.shifts[shiftID]; shift != nil {
		shift.cleaning = false
		shift.retryCleanup = s.now().Add(shiftCleanupBackoff)
	}
}

func (s *shiftStore) issue(input shiftRenewInput, authorized shiftRenewal) (shiftRenewOutput, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	shift, grant, status := s.scope(now, input.ShiftID, input.Path)
	if status != http.StatusOK {
		return shiftRenewOutput{}, status
	}
	if grant.id != authorized.grantID {
		return shiftRenewOutput{}, http.StatusForbidden
	}
	expires := minTime(now.Add(grantLifetime), shift.expires)
	seconds := int(expires.Sub(now).Seconds())
	if seconds <= 0 {
		return shiftRenewOutput{}, http.StatusGone
	}
	if len(grant.tokens) == shiftMaxAccessTokens {
		delete(s.tokens, grant.tokens[0])
		grant.tokens = grant.tokens[1:]
	}
	token := newShiftSecret()
	digest := secretKey(token)
	s.tokens[digest] = shiftAccess{shift: shift, path: input.Path, expires: expires}
	grant.tokens = append(grant.tokens, digest)
	return shiftRenewOutput{Token: token, ExpiresIn: seconds}, http.StatusOK
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (s *shiftStore) bearer(path string, digest [32]byte) (shiftAccess, *shiftGrant, bool) {
	access, ok := s.tokens[digest]
	now := s.now()
	if !ok || access.path != path || access.shift.ended || !now.Before(access.expires) || !now.Before(access.shift.expires) {
		return shiftAccess{}, nil, false
	}
	grant := access.shift.grants[path]
	return access, grant, !grant.revoked
}

func (s *shiftStore) readBearer(path, token string) (readGrant, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	access, grant, ok := s.bearer(path, secretKey(token))
	if !ok || grant.isAction() {
		return readGrant{}, false
	}
	return readGrant{
		code: grant.id, shiftID: access.shift.id, owner: access.shift.owner.actor, browser: access.shift.owner.browser,
		binding: grant.binding, expires: access.expires,
	}, true
}

func (s *shiftStore) actionBearer(path, token string) (actionGrant, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	digest := secretKey(token)
	access, grant, ok := s.bearer(path, digest)
	if !ok || !grant.isAction() {
		return actionGrant{}, false
	}
	g := access.shift.actionGrant(grant)
	if grant.operation.Policy == PolicyDelegated {
		g.tokenDigest = digest
	}
	return g, true
}

// A renewal may evict an unexpired short bearer while a mutation waits on a
// UUID or session lock. Admission must observe that exact bearer and grant.
func (s *shiftStore) admitsBearer(path string, original actionGrant, operation OperationDescriptor) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	access, grant, ok := s.bearer(path, original.tokenDigest)
	return ok && grant.id == original.id && access.shift.id == original.shiftID &&
		access.shift.owner.actor == original.actor && grant.operation == operation && operation.Policy == PolicyDelegated
}

func (s *shiftStore) actionBound(path, id string) (actionGrant, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, shift := range s.shifts {
		grant := shift.grants[path]
		if !shift.ended && grant != nil && grant.isAction() && grant.id == id && !grant.revoked && now.Before(shift.expires) {
			return shift.actionGrant(grant), true
		}
	}
	return actionGrant{}, false
}

func (s *workShift) actionGrant(grant *shiftGrant) actionGrant {
	return actionGrant{
		id: grant.id, shiftID: s.id, actor: s.owner.actor, browser: s.owner.browser, session: grant.binding, deadline: s.expires,
		operation: grant.operation,
	}
}

func (s *shiftStore) connections(path string, owner shiftOwner) []catalogConnection {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(s.now())
	connections := []catalogConnection{}
	for _, shift := range s.shifts {
		grant := shift.grants[path]
		if shift.ended || shift.owner != owner || grant == nil || grant.revoked {
			continue
		}
		kind := "read"
		if grant.confirmed {
			kind = "confirmed"
		} else if grant.operation.Policy == PolicyDelegated {
			kind = string(PolicyDelegated)
		}
		connections = append(connections, catalogConnection{ID: grant.id, Kind: kind, ExpiresAt: shift.expires, Shift: true})
	}
	return connections
}

func (s *shiftStore) revokeRead(path, id string, owner shiftOwner) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(s.now())
	for _, shift := range s.shifts {
		grant := shift.grants[path]
		if shift.owner == owner && grant != nil && !grant.isAction() && !grant.revoked && grant.id == id {
			s.revoke(shift, grant)
			return true
		}
	}
	return false
}

func (s *shiftStore) retireAction(path, browser, id string) ([]actionGrant, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(s.now())
	var retired []actionGrant
	for _, shift := range s.shifts {
		grant := shift.grants[path]
		if shift.owner.browser != browser || grant == nil || !grant.isAction() || (id != "" && grant.id != id) {
			continue
		}
		if !grant.revoked {
			s.revoke(shift, grant)
			grant.cleanup = true
		}
		if grant.cleanup {
			retired = append(retired, shift.actionGrant(grant))
		}
	}
	return retired, len(retired) != 0
}

func (s *shiftStore) revoke(shift *workShift, grant *shiftGrant) {
	shift.remaining--
	grant.revoked, grant.binding, grant.challenges = true, host.ReadSessionBinding{}, nil
	s.clearTokens(grant)
}

func (s *shiftStore) endBrowser(browser string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(s.now())
	for key, pair := range s.pairs {
		if pair.owner.browser == browser {
			delete(s.pairs, key)
		}
	}
	for key, denial := range s.denials {
		if denial.owner.browser == browser {
			delete(s.denials, key)
		}
	}
	for _, shift := range s.shifts {
		if shift.owner.browser != browser || shift.ended {
			continue
		}
		s.endShift(shift)
	}
}

func (s *shiftStore) endShift(shift *workShift) {
	shift.ended = true
	s.dropApproval(shift)
	for _, grant := range shift.grants {
		if !grant.revoked {
			s.revoke(shift, grant)
			grant.cleanup = grant.confirmed
		}
	}
	if !shift.hasCleanup() {
		delete(s.shifts, shift.id)
	}
}

func (s *shiftStore) clearRetired(retired []actionGrant) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, shift := range s.shifts {
		for _, grant := range shift.grants {
			if grant.cleanup && slices.ContainsFunc(retired, func(r actionGrant) bool { return r.id == grant.id }) {
				grant.cleanup = false
			}
		}
		if shift.ended && !shift.hasCleanup() {
			delete(s.shifts, id)
		}
	}
}
