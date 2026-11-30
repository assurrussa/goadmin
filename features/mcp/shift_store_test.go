package mcp //nolint:testpackage // Exercise the in-process authority and its concurrent transitions.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/host"
)

const (
	testShiftOrigin = "https://admin.example.test"
	testShiftRead   = "/agent/products"
	testShiftAction = "/agent/product-unpublish"
	testShiftOther  = "/agent/requests"
)

func TestShiftConsentOwnsSelectionAndIdempotentExchange(t *testing.T) {
	store, owner, key, _, now := shiftTestStore(t)
	code, secret, ok := store.start(netip.MustParseAddr("192.0.2.25"),
		[]string{testShiftRead, testShiftAction, testShiftOther}, key, true)
	require.True(t, ok)
	require.Regexp(t, codePattern, code)
	_, status := store.exchange(secret)
	require.Equal(t, http.StatusAccepted, status)

	pending, ok := store.requested(code, owner)
	require.True(t, ok)
	consent, ok := store.verify(pending.id, owner, []string{testShiftRead, testShiftAction, testShiftOther})
	require.True(t, ok)
	require.True(t, consent.remember)
	require.Equal(t, now.Add(pairLifetime), consent.expires)
	other := owner
	other.browser = "second-login"
	_, ok = store.verify(consent.id, other, []string{testShiftRead})
	require.False(t, ok)
	_, ok = store.status(consent.id, other)
	require.False(t, ok)
	again, ok := store.verify(consent.id, owner, []string{testShiftRead, testShiftAction, testShiftOther})
	require.True(t, ok)
	require.Equal(t, consent, again)
	decision, ok := store.status(consent.id, owner)
	require.True(t, ok)
	require.Equal(t, shiftPending, decision.Status)

	_, status = store.approve(consent.id, owner, map[string]*shiftGrant{"/agent/unrequested": {}})
	require.Equal(t, http.StatusConflict, status)
	*now = consent.expires.Add(-time.Second)
	out, status := store.approve(consent.id, owner, map[string]*shiftGrant{testShiftRead: {}})
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, shiftApproved, out.Status)
	require.Equal(t, []string{testShiftRead}, out.Paths)
	require.Equal(t, now.Add(shiftLifetime), *out.ExpiresAt)
	require.Empty(t, store.pairs)
	*now = consent.expires
	_, ok = store.requested(code, owner)
	require.False(t, ok)
	_, ok = store.status(consent.id, other)
	require.False(t, ok)
	recovered, ok := store.status(consent.id, owner)
	require.True(t, ok)
	require.Equal(t, out, recovered)
	recovered, status = store.checkApproval(consent.id, owner, []string{testShiftRead})
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, out, recovered)
	_, status = store.checkApproval(consent.id, owner, []string{testShiftAction})
	require.Equal(t, http.StatusConflict, status)
	exchanged, status := store.exchange(secret)
	require.Equal(t, http.StatusOK, status)
	require.True(t, validShiftID(exchanged.ShiftID))
	require.Equal(t, out.Paths, exchanged.Paths)
	retry, status := store.exchange(secret)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, exchanged, retry)
	_, status = store.challenge(shiftChallengeInput{ShiftID: exchanged.ShiftID, Path: testShiftAction})
	require.Equal(t, http.StatusForbidden, status)

	_, status = store.challenge(shiftChallengeInput{ShiftID: exchanged.ShiftID, Path: testShiftRead})
	require.Equal(t, http.StatusOK, status)
	*now = exchanged.ExpiresAt
	_, status = store.exchange(secret)
	require.Equal(t, http.StatusGone, status)
	_, ok = store.status(consent.id, owner)
	require.False(t, ok)
}

func TestShiftUnapprovedConsentExpires(t *testing.T) {
	store, owner, key, _, now := shiftTestStore(t)
	code, secret, ok := store.start(netip.MustParseAddr("192.0.2.25"), []string{testShiftRead}, key, false)
	require.True(t, ok)
	pending, ok := store.requested(code, owner)
	require.True(t, ok)
	_, ok = store.verify(pending.id, owner, []string{testShiftRead})
	require.True(t, ok)
	*now = pending.expires
	_, ok = store.requested(code, owner)
	require.False(t, ok)
	_, ok = store.verify(pending.id, owner, []string{testShiftRead})
	require.False(t, ok)
	_, status := store.approve(pending.id, owner, map[string]*shiftGrant{testShiftRead: {}})
	require.Equal(t, http.StatusNotFound, status)
	_, status = store.exchange(secret)
	require.Equal(t, http.StatusGone, status)
}

func TestShiftRefusesDeniedConsentAndEndsAtOriginalDeadline(t *testing.T) {
	store, owner, key, privateKey, now := shiftTestStore(t)
	source := netip.MustParseAddr("192.0.2.25")
	code, secret, ok := store.start(source, []string{testShiftRead}, key, false)
	require.True(t, ok)
	pending, ok := store.requested(code, owner)
	require.True(t, ok)
	consent, ok := store.verify(pending.id, owner, []string{testShiftRead})
	require.True(t, ok)
	*now = consent.expires.Add(-time.Second)
	out, status := store.deny(consent.id, owner)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, shiftDenied, out.Status)
	require.Empty(t, store.pairs)
	*now = consent.expires
	_, status = store.exchange(secret)
	require.Equal(t, http.StatusForbidden, status)
	retry, found := store.status(consent.id, owner)
	require.True(t, found)
	require.Equal(t, out, retry)
	retry, status = store.deny(consent.id, owner)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, out, retry)
	other := owner
	other.browser = "different-browser"
	_, found = store.status(consent.id, other)
	require.False(t, found)
	_, found = store.requested(code, owner)
	require.False(t, found)
	_, status = store.approve(consent.id, owner, map[string]*shiftGrant{testShiftRead: {}})
	require.Equal(t, http.StatusNotFound, status)
	*now = consent.expires.Add(shiftLifetime - time.Second)
	_, status = store.exchange(secret)
	require.Equal(t, http.StatusForbidden, status)
	*now = consent.expires.Add(shiftLifetime)
	_, status = store.exchange(secret)
	require.Equal(t, http.StatusGone, status)

	shift := approveShiftForTest(t, store, owner, key, []string{testShiftRead},
		map[string]*shiftGrant{testShiftRead: {}})
	*now = shift.ExpiresAt.Add(-time.Second)
	access := shiftBearerForTest(t, store, privateKey, shift.ShiftID, testShiftRead)
	require.Equal(t, 1, access.ExpiresIn)
	_, allowed := store.readBearer(testShiftRead, access.Token)
	require.True(t, allowed)
	*now = shift.ExpiresAt
	_, allowed = store.readBearer(testShiftRead, access.Token)
	require.False(t, allowed)
	_, status = store.challenge(shiftChallengeInput{ShiftID: shift.ShiftID, Path: testShiftRead})
	require.Equal(t, http.StatusGone, status)
}

func TestShiftDenialsAreBoundedAndDoNotOccupyPairingCapacity(t *testing.T) {
	store, owner, key, _, now := shiftTestStore(t)
	deny := func() string {
		t.Helper()
		code, secret, ok := store.start(netip.MustParseAddr("192.0.2.25"), []string{testShiftRead}, key, false)
		require.True(t, ok)
		pending, ok := store.requested(code, owner)
		require.True(t, ok)
		_, ok = store.verify(pending.id, owner, []string{testShiftRead})
		require.True(t, ok)
		_, status := store.deny(pending.id, owner)
		require.Equal(t, http.StatusOK, status)
		*now = now.Add(time.Second)
		return secret
	}
	oldest, second := deny(), deny()
	for range maxAgentRequests - 1 {
		deny()
	}
	require.Empty(t, store.pairs)
	require.Len(t, store.denials, maxAgentRequests)
	_, status := store.exchange(oldest)
	require.Equal(t, http.StatusGone, status)
	_, status = store.exchange(second)
	require.Equal(t, http.StatusForbidden, status)
}

func TestShiftRenewsPerPathAndRetiresStableActionBinding(t *testing.T) {
	store, owner, key, privateKey, now := shiftTestStore(t)
	shift := approveShiftForTest(t, store, owner, key,
		[]string{testShiftRead, testShiftAction}, map[string]*shiftGrant{
			testShiftRead: {}, testShiftAction: {confirmed: true},
		})
	access := shiftBearerForTest(t, store, privateKey, shift.ShiftID, testShiftAction)
	require.Equal(t, int(grantLifetime.Seconds()), access.ExpiresIn)
	grant, ok := store.actionBearer(testShiftAction, access.Token)
	require.True(t, ok)
	_, ok = store.readBearer(testShiftRead, access.Token)
	require.False(t, ok)

	*now = now.Add(grantLifetime)
	_, ok = store.actionBearer(testShiftAction, access.Token)
	require.False(t, ok)
	binding, ok := store.actionBound(testShiftAction, grant.id)
	require.True(t, ok)
	require.Equal(t, grant, binding)
	second := shiftBearerForTest(t, store, privateKey, shift.ShiftID, testShiftAction)
	current, ok := store.actionBearer(testShiftAction, second.Token)
	require.True(t, ok)
	require.Equal(t, grant.id, current.id)
	require.Equal(t, shift.ExpiresAt, current.deadline)
	read := shiftBearerForTest(t, store, privateKey, shift.ShiftID, testShiftRead)

	pending := signedShiftRenewal(t, store, privateKey, shift.ShiftID, testShiftAction)
	sig, ok := shiftDecode(pending.Signature, ed25519.SignatureSize)
	require.True(t, ok)
	validated, status := store.authorizeRenewal(pending, sig)
	require.Equal(t, http.StatusOK, status)
	retired, ok := store.retireAction(testShiftAction, owner.browser, grant.id)
	require.True(t, ok)
	require.Len(t, retired, 1)
	require.Equal(t, grant.id, retired[0].id)
	_, status = store.issue(pending, validated)
	require.Equal(t, http.StatusForbidden, status)
	_, ok = store.actionBearer(testShiftAction, second.Token)
	require.False(t, ok)
	_, ok = store.actionBound(testShiftAction, grant.id)
	require.False(t, ok)
	_, ok = store.readBearer(testShiftRead, read.Token)
	require.True(t, ok)

	again, ok := store.retireAction(testShiftAction, owner.browser, grant.id)
	require.True(t, ok)
	require.Equal(t, retired, again)
	store.clearRetired(retired)
	_, ok = store.retireAction(testShiftAction, owner.browser, grant.id)
	require.False(t, ok)
	readConnections := store.connections(testShiftRead, owner)
	require.Len(t, readConnections, 1)
	require.True(t, store.revokeRead(testShiftRead, readConnections[0].ID, owner))
	_, allowed := store.readBearer(testShiftRead, read.Token)
	require.False(t, allowed)
}

func TestShiftProofBindsOriginAndCanBeRedeemedOnce(t *testing.T) {
	store, owner, key, privateKey, _ := shiftTestStore(t)
	shift := approveShiftForTest(t, store, owner, key,
		[]string{testShiftRead}, map[string]*shiftGrant{testShiftRead: {}})
	request := signedShiftRenewal(t, store, privateKey, shift.ShiftID, testShiftRead)
	sig, ok := shiftDecode(request.Signature, ed25519.SignatureSize)
	require.True(t, ok)
	wrongMessage := shiftProof("https://other.example.test", request.ShiftID, request.Path, request.Challenge)
	wrongOrigin := ed25519.Sign(privateKey, wrongMessage)
	_, status := store.authorizeRenewal(request, wrongOrigin)
	require.Equal(t, http.StatusForbidden, status)

	var group sync.WaitGroup
	statuses := make(chan int, 2)
	for range 2 {
		group.Go(func() {
			_, code := store.authorizeRenewal(request, sig)
			statuses <- code
		})
	}
	group.Wait()
	require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, []int{<-statuses, <-statuses})
}

func TestShiftReadPermissionLossRetiresOnlyItsPath(t *testing.T) {
	store, owner, key, privateKey, _ := shiftTestStore(t)
	shift := approveShiftForTest(t, store, owner, key, []string{testShiftRead, testShiftOther}, map[string]*shiftGrant{
		testShiftRead: {}, testShiftOther: {},
	})
	access := shiftBearerForTest(t, store, privateKey, shift.ShiftID, testShiftRead)
	sibling := shiftBearerForTest(t, store, privateKey, shift.ShiftID, testShiftOther)
	request := signedShiftRenewal(t, store, privateKey, shift.ShiftID, testShiftRead)
	signature, ok := shiftDecode(request.Signature, ed25519.SignatureSize)
	require.True(t, ok)
	authorized, status := store.authorizeRenewal(request, signature)
	require.Equal(t, http.StatusOK, status)

	handler := resourceHandler{
		resource: Resource{Path: testShiftRead},
		catalog:  &Catalog{shift: store},
	}
	outage := errors.New("role preview authority unavailable")
	handler.resolveRead = func(ctx context.Context, _ host.ReadSessionBinding) (context.Context, host.Actor, error) {
		return ctx, host.Actor{}, outage
	}
	require.ErrorIs(t, handler.renewShift(t.Context(), authorized), outage)
	_, allowed := store.readBearer(testShiftRead, access.Token)
	require.True(t, allowed)

	handler.resolveRead = func(ctx context.Context, _ host.ReadSessionBinding) (context.Context, host.Actor, error) {
		return ctx, host.Actor{}, host.ErrReadSessionDenied
	}
	require.ErrorIs(t, handler.renewShift(t.Context(), authorized), host.ErrReadSessionDenied)
	_, status = store.issue(request, authorized)
	require.Equal(t, http.StatusForbidden, status)
	_, allowed = store.readBearer(testShiftRead, access.Token)
	require.False(t, allowed)
	_, allowed = store.readBearer(testShiftOther, sibling.Token)
	require.True(t, allowed)
}

func TestShiftCapacityReclaimsInactiveGroupsAndRetainsScopedDenial(t *testing.T) {
	store, owner, key, _, now := shiftTestStore(t)
	endedOwner := owner
	endedOwner.browser = "logout-owner"
	ended := approveShiftForTest(t, store, endedOwner, key, []string{testShiftAction},
		map[string]*shiftGrant{testShiftAction: {confirmed: true}})
	scoped := approveShiftForTest(t, store, owner, key, []string{testShiftRead},
		map[string]*shiftGrant{testShiftRead: {}})
	for range maxAgentRequests - 2 {
		approveShiftForTest(t, store, owner, key, []string{testShiftRead}, map[string]*shiftGrant{testShiftRead: {}})
	}
	code, _, ok := store.start(netip.MustParseAddr("192.0.2.25"), []string{testShiftRead}, key, false)
	require.True(t, ok)
	pending, ok := store.requested(code, owner)
	require.True(t, ok)
	_, ok = store.verify(pending.id, owner, []string{testShiftRead})
	require.True(t, ok)
	_, status := store.approve(pending.id, owner, map[string]*shiftGrant{testShiftRead: {}})
	require.Equal(t, http.StatusTooManyRequests, status)

	store.endBrowser(endedOwner.browser)
	_, status = store.approve(pending.id, owner, map[string]*shiftGrant{testShiftRead: {}})
	require.Equal(t, http.StatusOK, status)
	_, status = store.challenge(shiftChallengeInput{ShiftID: ended.ShiftID, Path: testShiftAction})
	require.Equal(t, http.StatusGone, status)
	retired, ok := store.retireAction(testShiftAction, endedOwner.browser, "")
	require.True(t, ok)
	require.Len(t, retired, 1)
	require.Contains(t, store.shifts, ended.ShiftID)
	store.clearRetired(retired)
	require.NotContains(t, store.shifts, ended.ShiftID)

	require.True(t, store.revokeRead(testShiftRead, store.shifts[scoped.ShiftID].grants[testShiftRead].id, owner))
	replacement := approveShiftForTest(t, store, owner, key, []string{testShiftRead},
		map[string]*shiftGrant{testShiftRead: {}})
	_, status = store.challenge(shiftChallengeInput{ShiftID: replacement.ShiftID, Path: testShiftRead})
	require.Equal(t, http.StatusOK, status)
	_, status = store.challenge(shiftChallengeInput{ShiftID: scoped.ShiftID, Path: testShiftRead})
	require.Equal(t, http.StatusForbidden, status)
	*now = scoped.ExpiresAt
	_, status = store.challenge(shiftChallengeInput{ShiftID: scoped.ShiftID, Path: testShiftRead})
	require.Equal(t, http.StatusGone, status)
}

func TestShiftRetentionPressureEvictsOnlyOldestInertDenial(t *testing.T) {
	store, owner, key, _, now := shiftTestStore(t)
	makeRevoked := func() shiftExchangeOutput {
		shift := approveShiftForTest(t, store, owner, key, []string{testShiftRead},
			map[string]*shiftGrant{testShiftRead: {}})
		require.True(t, store.revokeRead(testShiftRead, store.shifts[shift.ShiftID].grants[testShiftRead].id, owner))
		*now = now.Add(time.Second)
		return shift
	}
	pending := approveShiftForTest(t, store, owner, key, []string{testShiftAction},
		map[string]*shiftGrant{testShiftAction: {confirmed: true}})
	retired, ok := store.retireAction(testShiftAction, owner.browser, store.shifts[pending.ShiftID].grants[testShiftAction].id)
	require.True(t, ok)
	*now = now.Add(time.Second)
	partial := approveShiftForTest(t, store, owner, key, []string{testShiftRead, testShiftOther},
		map[string]*shiftGrant{testShiftRead: {}, testShiftOther: {}})
	require.True(t, store.revokeRead(testShiftRead, store.shifts[partial.ShiftID].grants[testShiftRead].id, owner))
	*now = now.Add(time.Second)
	oldest, next := makeRevoked(), makeRevoked()
	for range shiftMaxRecords - 4 {
		makeRevoked()
	}
	require.Len(t, store.shifts, shiftMaxRecords)

	approveShiftForTest(t, store, owner, key, []string{testShiftRead}, map[string]*shiftGrant{testShiftRead: {}})
	require.Len(t, store.shifts, shiftMaxRecords)
	_, status := store.challenge(shiftChallengeInput{ShiftID: oldest.ShiftID, Path: testShiftRead})
	require.Equal(t, http.StatusGone, status)
	_, status = store.challenge(shiftChallengeInput{ShiftID: next.ShiftID, Path: testShiftRead})
	require.Equal(t, http.StatusForbidden, status)
	_, status = store.challenge(shiftChallengeInput{ShiftID: partial.ShiftID, Path: testShiftRead})
	require.Equal(t, http.StatusForbidden, status)
	_, status = store.challenge(shiftChallengeInput{ShiftID: partial.ShiftID, Path: testShiftOther})
	require.Equal(t, http.StatusOK, status)
	stillPending, ok := store.retireAction(testShiftAction, owner.browser, retired[0].id)
	require.True(t, ok)
	require.Equal(t, retired, stillPending)
}

func TestShiftObservedLoginEndRetiresSiblingsAndKeepsActionCleanup(t *testing.T) {
	store, owner, key, privateKey, now := shiftTestStore(t)
	shift := approveShiftForTest(t, store, owner, key, []string{testShiftAction, testShiftRead},
		map[string]*shiftGrant{testShiftRead: {}, testShiftAction: {confirmed: true}})
	action := shiftBearerForTest(t, store, privateKey, shift.ShiftID, testShiftAction)
	binding, ok := store.actionBearer(testShiftAction, action.Token)
	require.True(t, ok)
	request := signedShiftRenewal(t, store, privateKey, shift.ShiftID, testShiftRead)
	signature, ok := shiftDecode(request.Signature, ed25519.SignatureSize)
	require.True(t, ok)
	authorization, status := store.authorizeRenewal(request, signature)
	require.Equal(t, http.StatusOK, status)

	require.Equal(t, http.StatusGone, store.endRenewal(request, authorization))
	_, status = store.challenge(shiftChallengeInput{ShiftID: shift.ShiftID, Path: testShiftAction})
	require.Equal(t, http.StatusGone, status)
	_, ok = store.actionBearer(testShiftAction, action.Token)
	require.False(t, ok)
	var attempts int
	expire := func(ctx context.Context, retired shiftRetirement) error {
		attempts++
		require.Equal(t, testShiftAction, retired.path)
		require.Equal(t, binding.id, retired.grant.id)
		require.Equal(t, owner.browser, retired.grant.browser)
		_, bounded := ctx.Deadline()
		require.True(t, bounded)
		if attempts == 1 {
			return errors.New("temporary action storage error")
		}
		store.clearRetired([]actionGrant{retired.grant})
		return nil
	}
	retryCleanup := func() int {
		return completeEndedDeviceShift(t.Context(), store, shift.ShiftID, testShiftRead, expire)
	}
	require.Equal(t, http.StatusServiceUnavailable, retryCleanup())
	require.Contains(t, store.shifts, shift.ShiftID)
	require.Equal(t, http.StatusServiceUnavailable, retryCleanup())
	require.Equal(t, 1, attempts)
	*now = now.Add(shiftCleanupBackoff)
	require.Equal(t, http.StatusGone, retryCleanup())
	require.Equal(t, 2, attempts)
	require.NotContains(t, store.shifts, shift.ShiftID)
}

func TestShiftObservedLoginEndFencesActionPersistence(t *testing.T) {
	const browser = "browser"
	var fences actionLoginFences
	_, commit := fences.acquire(browser)
	fence := fences.logins[browser]
	committed := false
	defer func() {
		if !committed {
			commit()
		}
	}()
	grant := actionGrant{id: "grant", browser: browser}
	expired := make(chan bool, 1)
	done := make(chan error, 1)
	go func() {
		done <- expireEndedShiftAction(t.Context(), &fences, grant, func(_ context.Context, retired []actionGrant) error {
			unlocked := fence.mu.TryLock()
			if unlocked {
				fence.mu.Unlock()
			}
			expired <- unlocked && len(retired) == 1 && retired[0].id == grant.id
			return nil
		})
	}()
	require.Eventually(t, func() bool {
		fences.mu.Lock()
		defer fences.mu.Unlock()
		return fence.refs == 2
	}, time.Second, time.Millisecond)
	require.Empty(t, expired)
	commit()
	committed = true
	select {
	case err := <-done:
		require.NoError(t, err)
		require.True(t, <-expired)
	case <-time.After(time.Second):
		t.Fatal("cleanup did not resume after proposal commit")
	}
}

func TestShiftLiveGrantDenialAndLoginEndHaveDifferentScope(t *testing.T) {
	store, owner, key, privateKey, _ := shiftTestStore(t)
	shift := approveShiftForTest(t, store, owner, key, []string{testShiftAction, testShiftRead},
		map[string]*shiftGrant{testShiftRead: {}, testShiftAction: {confirmed: true}})
	action := shiftBearerForTest(t, store, privateKey, shift.ShiftID, testShiftAction)
	read := shiftBearerForTest(t, store, privateKey, shift.ShiftID, testShiftRead)
	grant, ok := store.actionBearer(testShiftAction, action.Token)
	require.True(t, ok)
	h := actionHandler{action: Action{Path: testShiftAction}, catalog: &Catalog{shift: store}}

	transient := h.retireUnavailableShiftGrant(grant, errors.New("temporary role store outage"))
	require.Empty(t, transient)
	_, ok = store.actionBearer(testShiftAction, action.Token)
	require.True(t, ok)

	// Check identity even when the same browser has more than one shift.
	other := approveShiftForTest(t, store, owner, key, []string{testShiftAction},
		map[string]*shiftGrant{testShiftAction: {confirmed: true}})
	require.Equal(t, http.StatusForbidden, store.endObservedLogin(other.ShiftID, testShiftAction, grant.id, owner))

	pathOnly := h.retireUnavailableShiftGrant(grant, host.ErrReadSessionDenied)
	require.Empty(t, pathOnly.endedShift)
	require.Len(t, pathOnly.retired, 1)
	_, ok = store.actionBearer(testShiftAction, action.Token)
	require.False(t, ok)
	_, ok = store.readBearer(testShiftRead, read.Token)
	require.True(t, ok)

	// Evidence from an in-flight check identifies this shift even if a
	// concurrent permission check has already revoked the observing path.
	all := h.retireUnavailableShiftGrant(grant, host.ErrReadSessionEnded)
	require.Equal(t, shift.ShiftID, all.endedShift)
	_, ok = store.readBearer(testShiftRead, read.Token)
	require.False(t, ok)
	_, status := store.challenge(shiftChallengeInput{ShiftID: shift.ShiftID, Path: testShiftAction})
	require.Equal(t, http.StatusGone, status)
	_, status = store.challenge(shiftChallengeInput{ShiftID: other.ShiftID, Path: testShiftAction})
	require.Equal(t, http.StatusOK, status)
}

func TestShiftLogoutEndsAllPathsButPreservesPendingActionCleanup(t *testing.T) {
	store, owner, key, privateKey, _ := shiftTestStore(t)
	shift := approveShiftForTest(t, store, owner, key, []string{testShiftRead, testShiftAction}, map[string]*shiftGrant{
		testShiftRead: {}, testShiftAction: {confirmed: true},
	})
	read := shiftBearerForTest(t, store, privateKey, shift.ShiftID, testShiftRead)
	access := shiftBearerForTest(t, store, privateKey, shift.ShiftID, testShiftAction)
	action, ok := store.actionBearer(testShiftAction, access.Token)
	require.True(t, ok)

	other := owner
	other.browser = "different-browser"
	independent := approveShiftForTest(t, store, other, key, []string{testShiftRead}, map[string]*shiftGrant{testShiftRead: {}})
	store.endBrowser(owner.browser)

	for _, path := range shift.Paths {
		_, status := store.challenge(shiftChallengeInput{ShiftID: shift.ShiftID, Path: path})
		require.Equal(t, http.StatusGone, status)
		require.Empty(t, store.connections(path, owner))
	}
	_, ok = store.readBearer(testShiftRead, read.Token)
	require.False(t, ok)
	_, ok = store.actionBound(testShiftAction, action.id)
	require.False(t, ok)
	retired, ok := store.retireAction(testShiftAction, action.browser, "")
	require.True(t, ok)
	require.Len(t, retired, 1)
	require.Equal(t, action.id, retired[0].id)
	_, status := store.challenge(shiftChallengeInput{ShiftID: independent.ShiftID, Path: testShiftRead})
	require.Equal(t, http.StatusOK, status)
}

func shiftTestStore(t *testing.T) (*shiftStore, shiftOwner, ed25519.PublicKey, ed25519.PrivateKey, *time.Time) {
	t.Helper()
	key, privateKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	store := newShiftStore(testShiftOrigin)
	now := time.Date(2026, time.November, 27, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	return store, shiftOwner{actor: host.Actor{AdminID: 1, SubjectID: "subject"}, browser: "login"}, key, privateKey, &now
}

func approveShiftForTest(t *testing.T, store *shiftStore, owner shiftOwner, key ed25519.PublicKey,
	paths []string, grants map[string]*shiftGrant,
) shiftExchangeOutput {
	t.Helper()
	code, secret, ok := store.start(netip.MustParseAddr("192.0.2.25"), paths, key, false)
	require.True(t, ok)
	pending, ok := store.requested(code, owner)
	require.True(t, ok)
	consent, ok := store.verify(pending.id, owner, paths)
	require.True(t, ok)
	_, status := store.approve(consent.id, owner, grants)
	require.Equal(t, http.StatusOK, status)
	out, status := store.exchange(secret)
	require.Equal(t, http.StatusOK, status)
	return out
}

func signedShiftRenewal(t *testing.T, store *shiftStore, key ed25519.PrivateKey, shiftID, path string) shiftRenewInput {
	t.Helper()
	challenge, status := store.challenge(shiftChallengeInput{ShiftID: shiftID, Path: path})
	require.Equal(t, http.StatusOK, status)
	signature := ed25519.Sign(key, shiftProof(testShiftOrigin, shiftID, path, challenge))
	return shiftRenewInput{
		ShiftID: shiftID, Path: path, Challenge: challenge, Signature: base64.RawURLEncoding.EncodeToString(signature),
	}
}

func shiftBearerForTest(t *testing.T, store *shiftStore, key ed25519.PrivateKey, shiftID, path string) shiftRenewOutput {
	t.Helper()
	request := signedShiftRenewal(t, store, key, shiftID, path)
	signature, ok := shiftDecode(request.Signature, ed25519.SignatureSize)
	require.True(t, ok)
	authorized, status := store.authorizeRenewal(request, signature)
	require.Equal(t, http.StatusOK, status)
	out, status := store.issue(request, authorized)
	require.Equal(t, http.StatusOK, status)
	return out
}
