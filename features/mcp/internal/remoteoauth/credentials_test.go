package remoteoauth //nolint:testpackage // Exercise persisted credential projection without exporting internals.

import (
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ory/fosite"
	"github.com/stretchr/testify/require"
)

func TestSnapshotRetainsOnlyProtocolFieldsNeededForCredential(t *testing.T) {
	now := time.Now().UTC()
	const discarded = "do-not-retain"
	request := &fosite.Request{
		ID: uuid.NewString(), Client: &fosite.DefaultClient{ID: "public-test-client"}, RequestedAt: now,
		Form: url.Values{
			"redirect_uri": {"https://chatgpt.com/connector/oauth/test"}, "code_challenge": {"synthetic-challenge"},
			"code_challenge_method": {"S256"}, "code": {discarded}, "refresh_token": {discarded},
			"state": {discarded}, "client_secret": {discarded}, "code_verifier": {discarded},
		},
		Session: &fosite.DefaultSession{Subject: "canonical-test-subject", ExpiresAt: map[fosite.TokenType]time.Time{
			fosite.AuthorizeCode: now.Add(time.Minute), fosite.AccessToken: now.Add(time.Minute), fosite.RefreshToken: now.Add(time.Hour),
		}},
	}
	for _, tc := range []struct {
		kind      credentialKind
		tokenType fosite.TokenType
		form      url.Values
	}{
		{codeCredential, fosite.AuthorizeCode, url.Values{"redirect_uri": request.Form["redirect_uri"]}},
		{pkceCredential, fosite.AuthorizeCode, url.Values{
			"code_challenge": request.Form["code_challenge"], "code_challenge_method": {"S256"},
		}},
		{accessCredential, fosite.AccessToken, url.Values{}},
		{refreshCredential, fosite.RefreshToken, url.Values{}},
	} {
		t.Run(string(tc.kind), func(t *testing.T) {
			snapshot, expiry, err := snapshotRequest(tc.kind, request)
			require.NoError(t, err)
			require.Equal(t, tc.form, snapshot.Form)
			require.Equal(t, request.GetSession().GetSubject(), snapshot.Subject)
			require.Equal(t, request.GetSession().GetExpiresAt(tc.tokenType), expiry)
			require.Equal(t, map[fosite.TokenType]time.Time{tc.tokenType: expiry}, snapshot.ExpiresAt)
		})
	}
}
