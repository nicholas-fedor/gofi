// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// testAccountToken is the account token the fake plex.tv hands out.
const testAccountToken = "account-token-1"

// sentRequest is what one plex.tv request carried.
type sentRequest struct {
	// header holds the request's headers.
	header http.Header
	// query holds the request's query.
	query url.Values
	// method is the request's method.
	method string
}

// tap records each request and passes it on to the fake.
type tap struct {
	// requests holds the requests in the order they were sent.
	requests []sentRequest
}

// RoundTrip records the request and sends it over the default transport.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the fake's response.
//   - error: the transport failure.
func (t *tap) RoundTrip(req *http.Request) (*http.Response, error) {
	t.requests = append(t.requests, sentRequest{header: req.Header.Clone(), query: req.URL.Query(), method: req.Method})

	return http.DefaultTransport.RoundTrip(req)
}

// assertIdentity asserts that every request named gofi with its product and client identifier.
//
// Parameters:
//   - t: the test.
//   - sent: the requests.
func assertIdentity(t *testing.T, sent []sentRequest) {
	t.Helper()

	for _, req := range sent {
		assert.Equal(t, testClient, req.header.Get("X-Plex-Client-Identifier"))
		assert.Equal(t, build.Name, req.header.Get("X-Plex-Product"))
	}
}

// newTestTV returns a plex.tv client against the fake, with the tap its requests pass through.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//
// Returns:
//   - *TV: the client.
//   - *tap: the requests the client sent.
func newTestTV(t *testing.T, fake *plextest.Fake) (*TV, *tap) {
	t.Helper()

	sent := &tap{requests: nil}

	tv, err := NewTV(&http.Client{Transport: sent, CheckRedirect: nil, Jar: nil, Timeout: 0}, fake.URL(), testClient)
	require.NoError(t, err)

	return tv, sent
}

// TestSignIn covers the whole sign-in: a PIN, the link for the user, the claim waiting until
// approval and then returning the account token, and the account's servers. The fake approves
// the PIN on the second claim.
func TestSignIn(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 1, [2]int{1, 0})
	tv, sent := newTestTV(t, fake)
	ctx := t.Context()

	pin, err := tv.CreatePIN(ctx)
	require.NoError(t, err)
	assert.Equal(t, PIN{Code: "abcdefgh", ID: 42}, pin)
	require.Len(t, sent.requests, 1)
	assert.Equal(t, http.MethodPost, sent.requests[0].method)
	assert.Equal(t, "true", sent.requests[0].query.Get("strong"))

	link := tv.AuthURL(pin)
	assert.True(t, strings.HasPrefix(link, "https://app.plex.tv/auth#?"))
	assert.Contains(t, link, "code=abcdefgh")
	assert.Contains(t, link, "clientID="+testClient)

	_, err = tv.Claim(ctx, pin)
	require.ErrorIs(t, err, ErrPending)

	token, err := tv.Claim(ctx, pin)
	require.NoError(t, err)
	assert.Equal(t, testAccountToken, token.Reveal())

	servers, err := tv.Servers(ctx, token)
	require.NoError(t, err)
	require.Len(t, servers, 1, "only servers are listed")
	assert.Equal(t, testMachine, servers[0].ClientIdentifier)
	assert.True(t, bool(servers[0].Owned))
	assert.True(t, bool(servers[0].Connections[0].Local))

	_, err = tv.Servers(ctx, secrets.New("wrong"))
	require.ErrorIs(t, err, pms.ErrExpired)

	assert.Len(t, sent.requests, 5, "a PIN, two claims and two server lists")
	assertIdentity(t, sent.requests)
}

// TestLinkPIN covers a sign-in with a short code to enter at the link page, which says how long
// it stays valid.
func TestLinkPIN(t *testing.T) {
	t.Parallel()

	tv, sent := newTestTV(t, plextest.New(t, 0, [2]int{1, 0}))

	pin, err := tv.CreateLinkPIN(t.Context())
	require.NoError(t, err)
	assert.Equal(t, PIN{Code: "K7Q4", ID: 43, ExpiresIn: 900}, pin)
	require.Len(t, sent.requests, 1)
	assert.Equal(t, http.MethodPost, sent.requests[0].method)
	assert.Equal(t, "false", sent.requests[0].query.Get("strong"))
	assertIdentity(t, sent.requests)
	assert.Equal(t, "https://plex.tv/link", LinkPage)
}

// TestNewTVBadBase covers a plex.tv address that does not parse.
func TestNewTVBadBase(t *testing.T) {
	t.Parallel()

	_, err := NewTV(httpx.NewClient(), "::", testClient)
	require.ErrorIs(t, err, pms.ErrBadResponse)
}

// TestFlexBool covers every form Plex sends a flag in.
func TestFlexBool(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]bool{`true`: true, `false`: false, `1`: true, `0`: false, `"1"`: true, `"0"`: false, `null`: false} {
		var flag flexBool

		require.NoError(t, flag.UnmarshalJSON([]byte(raw)), raw)
		assert.Equal(t, want, bool(flag), raw)
	}

	var flag flexBool

	require.Error(t, flag.UnmarshalJSON([]byte(`[1]`)))
	require.Error(t, flag.UnmarshalJSON([]byte(`nope`)))
}

// TestRedirectsKeepTheToken covers the account token staying with plex.tv. A redirect of plex.tv
// to another server reaches nothing and fails with [httpx.ErrUnsafeRedirect]. That holds over
// plain http and from https to plain http.
func TestRedirectsKeepTheToken(t *testing.T) {
	t.Parallel()

	token := secrets.New(testServerToken)

	for _, start := range []func(*testing.T, string, int) *httptest.Server{
		httpxtest.NewRedirect, httpxtest.NewTLSRedirect,
	} {
		rec := httpxtest.NewRecorder(t)
		origin := start(t, rec.URL(), http.StatusFound)

		tv, err := NewTV(origin.Client(), origin.URL, testClient)
		require.NoError(t, err)

		_, err = tv.Servers(t.Context(), token)
		require.ErrorIs(t, err, httpx.ErrUnsafeRedirect)
		assert.NotContains(t, err.Error(), testServerToken)
		assert.Empty(t, rec.Requests(), "the other server never hears from gofi")
	}
}

// TestTokenStaysOffPublicHTTP covers plex.tv requests refusing to carry a token over plain http
// to a public address or a host name. The refusal comes before anything is sent. Requests
// without a token, such as a new PIN, go anywhere.
func TestTokenStaysOffPublicHTTP(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	token := secrets.New(testServerToken)

	for _, address := range []string{
		"http://203.0.113.7:32400", "http://plex.example.com:32400", "http://[2001:db8::7]:32400",
	} {
		rec := plextest.NewRecorder()

		tv, err := NewTV(rec.Client(), address, testClient)
		require.NoError(t, err)

		_, err = tv.Servers(ctx, token)
		require.ErrorIs(t, err, pms.ErrInsecure, address)

		assert.Empty(t, rec.Sent(), "nothing reaches %s", address)

		_, err = tv.CreatePIN(ctx)
		require.ErrorIs(t, err, pms.ErrBadResponse, "a request without a token goes, and the recorder is no plex.tv")
		require.Len(t, rec.Sent(), 1)
		assert.Empty(t, rec.Sent()[0].Token)
	}
}

// TestPlexErrorsStatus covers the status a Plex failure gives its source: signed out of plex.tv
// asks to sign in again, and a server that refuses transient tokens counts as offline.
func TestPlexErrorsStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, source.StatusSignIn, source.StatusOf(fmt.Errorf("den: %w", ErrSignedOut)))
	assert.Equal(t, source.StatusOffline, source.StatusOf(pms.ErrForbidden))
}
