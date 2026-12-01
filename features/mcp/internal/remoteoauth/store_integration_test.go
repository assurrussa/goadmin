//go:build integration

package remoteoauth_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ory/fosite"
	"github.com/ory/fosite/compose"
	"github.com/ory/fosite/handler/oauth2"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/features/mcp/internal/remoteoauth"
	"github.com/assurrussa/goadmin/host"
	"github.com/assurrussa/goadmin/tests"
)

const (
	testIssuer        = "https://admin.example.test/oauth"
	testResource      = "https://admin.example.test/mcp"
	testRedirect      = "https://chatgpt.com/connector/oauth/synthetic"
	testClientID      = "synthetic-client"
	testOtherClient   = "another-synthetic-client"
	testSubject       = "canonical-test-subject"
	testCodeVerifier  = "J_YmZkrNgxth46A045hhof_XX-synthetic-verifier7"
	testCodeGrant     = string(fosite.GrantTypeAuthorizationCode)
	paramClientID     = "client_id"
	paramResource     = "resource"
	paramGrantType    = "grant_type"
	paramCodeVerifier = "code_verifier"
	paramCode         = "code"
	paramRedirectURI  = "redirect_uri"
	paramRefreshToken = "refresh_token"
	testScopeRead     = "read"
	testScopeOffline  = "offline_access"
)

type oauthFixture struct {
	store    *remoteoauth.Store
	provider fosite.OAuth2Provider
	strategy oauth2.CoreStrategy
}

func testPublicClient(id string) *fosite.DefaultClient {
	return &fosite.DefaultClient{
		ID: id, Public: true, RedirectURIs: []string{testRedirect}, Audience: []string{testResource},
		GrantTypes: []string{testCodeGrant, paramRefreshToken}, ResponseTypes: []string{paramCode},
		Scopes: []string{testScopeRead, testScopeOffline},
	}
}

func newOAuthFixture(t *testing.T, tx host.StoragePgsqlTxManager) oauthFixture {
	t.Helper()
	store, err := remoteoauth.NewStore(tx, testIssuer, testResource,
		testPublicClient(testClientID), testPublicClient(testOtherClient))
	require.NoError(t, err)
	cfg := &fosite.Config{
		GlobalSecret: bytes.Repeat([]byte{0x61}, sha256.Size), EnforcePKCE: true, EnforcePKCEForPublicClients: true,
		AuthorizeCodeLifespan: 3 * time.Minute, AccessTokenLifespan: 5 * time.Minute, RefreshTokenLifespan: time.Hour,
		RefreshTokenScopes: []string{testScopeOffline},
	}
	strategy := compose.NewOAuth2HMACStrategy(cfg)
	return oauthFixture{store, compose.Compose(cfg, store, strategy,
		compose.OAuth2AuthorizeExplicitFactory, compose.OAuth2RefreshTokenGrantFactory, compose.OAuth2PKCEFactory,
		compose.OAuth2TokenRevocationFactory, compose.OAuth2TokenIntrospectionFactory), strategy}
}

func (f oauthFixture) authorize(t *testing.T, grantID string) string {
	t.Helper()
	digest := sha256.Sum256([]byte(testCodeVerifier))
	values := url.Values{
		paramClientID: {testClientID}, paramRedirectURI: {testRedirect}, "response_type": {paramCode},
		"state": {"synthetic-test-state"}, "scope": {"read offline_access"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])}, "code_challenge_method": {"S256"},
		paramResource: {testResource},
	}
	var code string
	require.NoError(t, f.store.RunInTx(t.Context(), func(ctx context.Context) error {
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, testIssuer+"/authorize?"+values.Encode(), nil)
		request, err := f.provider.NewAuthorizeRequest(ctx, r)
		if err != nil {
			return err
		}
		request.SetID(grantID)
		request.SetRequestedAudience(fosite.Arguments{testResource})
		request.GrantAudience(testResource)
		request.GrantScope(testScopeRead)
		request.GrantScope(testScopeOffline)
		response, err := f.provider.NewAuthorizeResponse(ctx, request, &fosite.DefaultSession{Subject: testSubject})
		if err == nil {
			code = response.GetCode()
		}
		return err
	}))
	return code
}

func oauthPost(ctx context.Context, path string, form url.Values) *http.Request {
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, testIssuer+path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func (f oauthFixture) token(ctx context.Context, form url.Values) (fosite.AccessResponder, string, error) {
	var response fosite.AccessResponder
	var replayID string
	var denial error
	err := f.store.RunInTx(ctx, func(ctx context.Context) error {
		credential := form.Get(paramCode)
		if form.Get(paramGrantType) == paramRefreshToken {
			credential = form.Get(paramRefreshToken)
		}
		ctx = remoteoauth.WithCredential(ctx, form.Get(paramClientID), credential, f.strategy)
		request, err := f.provider.NewAccessRequest(ctx, oauthPost(ctx, "/token", form), &fosite.DefaultSession{})
		if err != nil {
			if id, revoked := remoteoauth.ReplayRevoked(ctx); revoked {
				replayID, denial = id, err
				return nil
			}
			return err
		}
		response, err = f.provider.NewAccessResponse(ctx, request)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	return response, replayID, denial
}

func (f oauthFixture) checkAccess(ctx context.Context, value string) error {
	return f.store.RunInTx(ctx, func(ctx context.Context) error {
		_, _, err := f.provider.IntrospectToken(ctx, value, fosite.AccessToken, &fosite.DefaultSession{}, testScopeRead)
		return err
	})
}

func TestDurableFositePKCEAndRefreshReplay(t *testing.T) {
	db, _, clean := tests.PrepareDB(t.Context(), t, "MCPFOauthState")
	t.Cleanup(func() { clean(context.Background()) })
	tx := host.NewTxManager(db)
	f := newOAuthFixture(t, tx)
	grantID := uuid.NewString()
	code := f.authorize(t, grantID)
	codeForm := url.Values{
		paramGrantType: {testCodeGrant}, paramClientID: {testClientID}, paramCode: {code},
		paramRedirectURI: {testRedirect}, paramCodeVerifier: {strings.Repeat("x", 43)}, paramResource: {testResource},
	}
	_, replay, err := f.token(t.Context(), codeForm)
	require.ErrorIs(t, err, fosite.ErrInvalidGrant)
	require.Empty(t, replay)

	// The invalid verifier is rolled back with its PKCE deletion. A restarted
	// handler with the same key can use the original code and client metadata.
	f = newOAuthFixture(t, tx)
	codeForm.Set(paramCodeVerifier, testCodeVerifier)
	first, replay, err := f.token(t.Context(), codeForm)
	require.NoError(t, err)
	require.Empty(t, replay)
	require.NoError(t, f.checkAccess(t.Context(), first.GetAccessToken()))

	codeForm.Set(paramClientID, testOtherClient)
	_, replay, err = f.token(t.Context(), codeForm)
	require.ErrorIs(t, err, fosite.ErrInvalidGrant)
	require.Empty(t, replay)
	require.NoError(t, f.checkAccess(t.Context(), first.GetAccessToken()))

	storedRefresh, ok := first.GetExtra(paramRefreshToken).(string)
	require.True(t, ok)
	refreshForm := url.Values{
		paramGrantType: {paramRefreshToken}, paramClientID: {testClientID},
		paramRefreshToken: {storedRefresh}, paramResource: {testResource},
	}
	second, replay, err := f.token(t.Context(), refreshForm)
	require.NoError(t, err)
	require.Empty(t, replay)
	require.Error(t, f.checkAccess(t.Context(), first.GetAccessToken()))
	require.NoError(t, f.checkAccess(t.Context(), second.GetAccessToken()))

	_, replay, err = f.token(t.Context(), refreshForm)
	require.ErrorIs(t, err, fosite.ErrInvalidGrant)
	require.Equal(t, grantID, replay)
	require.Error(t, f.checkAccess(t.Context(), second.GetAccessToken()))
}

func TestDurableDCRAndScopedCredentialRevocation(t *testing.T) {
	db, _, clean := tests.PrepareDB(t.Context(), t, "MCPFRemoteDCR")
	t.Cleanup(func() { clean(context.Background()) })
	tx := host.NewTxManager(db)
	f := newOAuthFixture(t, tx)
	client := testPublicClient("registered-chatgpt")
	require.NoError(t, f.store.RunInTx(t.Context(), func(ctx context.Context) error {
		_, err := f.store.RegisterClient(ctx, client)
		return err
	}))
	f = newOAuthFixture(t, tx)
	require.NoError(t, f.store.RunInTx(t.Context(), func(ctx context.Context) error {
		loaded, err := f.store.GetClient(ctx, client.ID)
		require.NoError(t, err)
		require.Equal(t, client.RedirectURIs, loaded.GetRedirectURIs())
		_, err = f.store.RegisterClient(ctx, testPublicClient(testClientID))
		require.Error(t, err)
		retried := testPublicClient("retry-suggested-id")
		retried.Scopes = []string{testScopeRead}
		reused, err := f.store.RegisterClient(ctx, retried)
		require.NoError(t, err)
		require.Equal(t, client, reused)
		return nil
	}))
	grantID := uuid.NewString()
	code := f.authorize(t, grantID)
	form := url.Values{
		paramGrantType: {testCodeGrant}, paramClientID: {testClientID}, paramCode: {code},
		paramRedirectURI: {testRedirect}, paramCodeVerifier: {testCodeVerifier}, paramResource: {testResource},
	}
	issued, _, err := f.token(t.Context(), form)
	require.NoError(t, err)
	require.NoError(t, f.checkAccess(t.Context(), issued.GetAccessToken()))
	anotherResource, err := remoteoauth.NewStore(tx, testIssuer, "https://other.example.test/mcp")
	require.NoError(t, err)
	require.NoError(t, anotherResource.RunInTx(t.Context(), func(ctx context.Context) error {
		return anotherResource.RevokeCredentials(ctx, grantID)
	}))
	require.NoError(t, f.checkAccess(t.Context(), issued.GetAccessToken()))
	require.NoError(t, f.store.RunInTx(t.Context(), func(ctx context.Context) error {
		ctx = remoteoauth.WithCredential(ctx, testClientID, issued.GetAccessToken(), f.strategy)
		form := url.Values{paramClientID: {testClientID}, "token": {issued.GetAccessToken()}, "token_type_hint": {"access_token"}}
		if err := f.provider.NewRevocationRequest(ctx, oauthPost(ctx, "/revoke", form)); err != nil {
			return err
		}
		revoked, ok := remoteoauth.RevokedRequest(ctx)
		require.True(t, ok)
		require.Equal(t, grantID, revoked)
		return nil
	}))
	require.Error(t, f.checkAccess(t.Context(), issued.GetAccessToken()))
}

func TestDynamicRegistrationCapacitySurvivesRestart(t *testing.T) {
	db, _, clean := tests.PrepareDB(t.Context(), t, "MCPFRegistrationLimit")
	t.Cleanup(func() { clean(context.Background()) })
	tx := host.NewTxManager(db)
	f := newOAuthFixture(t, tx)
	require.NoError(t, f.store.RunInTx(t.Context(), func(ctx context.Context) error {
		for i := range 128 {
			registration := testPublicClient(fmt.Sprintf("synthetic-registration-%d", i))
			registration.RedirectURIs = []string{fmt.Sprintf("%s-%d", testRedirect, i)}
			if _, err := f.store.RegisterClient(ctx, registration); err != nil {
				return err
			}
		}
		return nil
	}))
	f = newOAuthFixture(t, tx)
	require.ErrorIs(t, f.store.RunInTx(t.Context(), func(ctx context.Context) error {
		_, err := f.store.RegisterClient(ctx, testPublicClient("new-dynamic-client"))
		return err
	}), remoteoauth.ErrRegistrationCapacity)
	require.NoError(t, f.store.RunInTx(t.Context(), func(ctx context.Context) error {
		_, err := f.store.GetClient(ctx, testClientID)
		require.NoError(t, err)
		registration := testPublicClient("retry-dynamic-client")
		registration.RedirectURIs = []string{testRedirect + "-0"}
		reused, err := f.store.RegisterClient(ctx, registration)
		require.NoError(t, err)
		require.Equal(t, "synthetic-registration-0", reused.ID)
		return nil
	}))
	pool := db.DB().Pool()
	_, err := pool.Exec(t.Context(), `UPDATE admin_mcp_oauth_clients SET last_registered_at=clock_timestamp()-interval '25 hours'
		WHERE issuer=$1 AND resource=$2 AND client_id='synthetic-registration-1'`, testIssuer, testResource)
	require.NoError(t, err)
	require.NoError(t, f.store.RunInTx(t.Context(), func(ctx context.Context) error {
		_, err := f.store.RegisterClient(ctx, testPublicClient("new-dynamic-client"))
		return err
	}))
	var count int
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT count(*) FROM admin_mcp_oauth_clients`).Scan(&count))
	require.Equal(t, 128, count)
}

func TestDynamicRegistrationReclaimsOnlyUnclaimedClientsWithoutLiveReferences(t *testing.T) {
	db, _, clean := tests.PrepareDB(t.Context(), t, "MCPFRegistrationCleanup")
	t.Cleanup(func() { clean(context.Background()) })
	f := newOAuthFixture(t, host.NewTxManager(db))
	pool := db.DB().Pool()
	clientIDs := []string{"stale-orphan", "stale-claimed", "stale-credential", "stale-grant", "stale-locked"}
	clients := make(map[string]*fosite.DefaultClient, len(clientIDs))
	for _, id := range clientIDs {
		client := testPublicClient(id)
		client.RedirectURIs = []string{testRedirect + "-" + id}
		clients[id] = client
		require.NoError(t, f.store.RunInTx(t.Context(), func(ctx context.Context) error {
			_, err := f.store.RegisterClient(ctx, client)
			return err
		}))
	}
	newRequest := func(clientID string, kind fosite.TokenType, expiry time.Time) *fosite.Request {
		session := &fosite.DefaultSession{Subject: testSubject}
		session.SetExpiresAt(kind, expiry)
		return &fosite.Request{
			ID: uuid.NewString(), Client: clients[clientID], Session: session,
			RequestedAt: time.Now(), GrantedAudience: fosite.Arguments{testResource},
		}
	}
	require.NoError(t, f.store.RunInTx(t.Context(), func(ctx context.Context) error {
		claimed := newRequest("stale-claimed", fosite.AuthorizeCode, time.Now().Add(-time.Second))
		if err := f.store.CreateAuthorizeCodeSession(ctx, "past-claimed-code-signature", claimed); err != nil {
			return err
		}
		live := newRequest("stale-credential", fosite.AccessToken, time.Now().Add(time.Hour))
		return f.store.CreateAccessTokenSession(ctx, "live-credential-signature", live)
	}))
	_, err := pool.Exec(t.Context(), `INSERT INTO admin_mcp_remote_grants
		(id,issuer,resource,client_id,actor_admin_id,actor_subject_id,operations,created_at,expires_at)
		VALUES($1,$2,$3,'stale-grant',1,$4,'[{}]',clock_timestamp(),clock_timestamp()+interval '1 hour')`,
		uuid.New(), testIssuer, testResource, uuid.New())
	require.NoError(t, err)
	_, err = pool.Exec(t.Context(), `UPDATE admin_mcp_oauth_clients SET last_registered_at=clock_timestamp()-interval '25 hours'`)
	require.NoError(t, err)
	var permanentlyClaimed bool
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT claimed_at IS NOT NULL FROM admin_mcp_oauth_clients
		WHERE issuer=$1 AND resource=$2 AND client_id='stale-claimed'`, testIssuer, testResource).Scan(&permanentlyClaimed))
	require.True(t, permanentlyClaimed)

	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	require.NoError(t, f.store.RunInTx(ctx, func(authorizationCtx context.Context) error {
		_, err := f.store.GetClient(authorizationCtx, "stale-locked")
		require.NoError(t, err)
		// A separate registration transaction may collect other rows but must
		// not block on or remove the client's in-flight authorization lock.
		return f.store.RunInTx(ctx, func(ctx context.Context) error {
			_, err := f.store.RegisterClient(ctx, testPublicClient("new-registration"))
			return err
		})
	}))
	require.NoError(t, f.store.RunInTx(ctx, func(ctx context.Context) error {
		_, err := f.store.GetClient(ctx, "stale-orphan")
		require.ErrorIs(t, err, fosite.ErrNotFound)
		for _, id := range []string{"stale-claimed", "stale-credential", "stale-grant", "stale-locked", "new-registration"} {
			_, err := f.store.GetClient(ctx, id)
			require.NoError(t, err, "DCR client %s must remain", id)
		}
		return nil
	}))
}

func TestConcurrentDynamicRegistrationReusesExactScopedCallback(t *testing.T) {
	db, _, clean := tests.PrepareDB(t.Context(), t, "MCPFRegistrationRace")
	t.Cleanup(func() { clean(context.Background()) })
	tx := host.NewTxManager(db)
	f := newOAuthFixture(t, tx)
	type registrationResult struct {
		id  string
		err error
	}
	ready := make(chan struct{})
	results := make(chan registrationResult, 2)
	for _, id := range []string{"concurrent-one", "concurrent-two"} {
		go func() {
			<-ready
			var result registrationResult
			result.err = f.store.RunInTx(t.Context(), func(ctx context.Context) error {
				client, err := f.store.RegisterClient(ctx, testPublicClient(id))
				if err == nil {
					result.id = client.ID
				}
				return err
			})
			results <- result
		}()
	}
	close(ready)
	first, second := <-results, <-results
	require.NoError(t, first.err)
	require.NoError(t, second.err)
	require.Equal(t, first.id, second.id)
	require.NotEmpty(t, first.id)
	const otherResource = "https://other.example.test/mcp"
	isolated, err := remoteoauth.NewStore(tx, testIssuer, otherResource)
	require.NoError(t, err)
	require.NoError(t, isolated.RunInTx(t.Context(), func(ctx context.Context) error {
		input := testPublicClient("isolated-registration")
		input.Audience = []string{otherResource}
		client, err := isolated.RegisterClient(ctx, input)
		require.NoError(t, err)
		require.Equal(t, input.ID, client.ID)
		return nil
	}))
}

func TestConcurrentRefreshProducesAtMostOnePairAndRetiresReplayedFamily(t *testing.T) {
	db, _, clean := tests.PrepareDB(t.Context(), t, "MCPFRefreshRace")
	t.Cleanup(func() { clean(context.Background()) })
	f := newOAuthFixture(t, host.NewTxManager(db))
	grantID := uuid.NewString()
	code := f.authorize(t, grantID)
	initial, _, err := f.token(t.Context(), url.Values{
		paramGrantType: {testCodeGrant}, paramClientID: {testClientID}, paramCode: {code},
		paramRedirectURI: {testRedirect}, paramCodeVerifier: {testCodeVerifier}, paramResource: {testResource},
	})
	require.NoError(t, err)
	refresh, ok := initial.GetExtra(paramRefreshToken).(string)
	require.True(t, ok)
	form := url.Values{
		paramGrantType: {paramRefreshToken}, paramClientID: {testClientID},
		paramRefreshToken: {refresh}, paramResource: {testResource},
	}
	type result struct {
		response fosite.AccessResponder
		replayID string
		err      error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	for range 2 {
		go func() {
			<-start
			response, replayID, err := f.token(t.Context(), form)
			results <- result{response, replayID, err}
		}()
	}
	close(start)
	var issued fosite.AccessResponder
	var denied int
	for range 2 {
		result := <-results
		if result.err != nil {
			require.ErrorIs(t, result.err, fosite.ErrInvalidGrant)
			require.Equal(t, grantID, result.replayID)
			denied++
			continue
		}
		issued = result.response
	}
	require.Equal(t, 1, denied)
	require.NotNil(t, issued)
	require.Error(t, f.checkAccess(t.Context(), issued.GetAccessToken()))
}
