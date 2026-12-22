// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloudtest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// send sends a request through a client and returns its status and body.
//
// Parameters:
//   - t: the test.
//   - client: the client.
//   - req: the request.
//
// Returns:
//   - int: the status code.
//   - string: the body.
//   - http.Header: the header.
func send(t *testing.T, client *http.Client, req *http.Request) (int, string, http.Header) {
	t.Helper()

	resp, err := client.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp.StatusCode, string(body), resp.Header
}

// get builds a GET request with an optional access token.
//
// Parameters:
//   - t: the test.
//   - target: the address.
//   - access: the access token, or empty for none.
//
// Returns:
//   - *http.Request: the request.
func get(t *testing.T, target, access string) *http.Request {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)
	require.NoError(t, err)

	if access != "" {
		req.Header.Set("Authorization", "OAuth "+access)
	}

	return req
}

// post builds a form POST to the token endpoint.
//
// Parameters:
//   - t: the test.
//   - fake: the fake the request goes to.
//   - form: the form.
//
// Returns:
//   - *http.Request: the request.
func post(t *testing.T, fake *Fake, form url.Values) *http.Request {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, fake.TokenURL(), strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	return req
}

// TestFakeSignIn covers the fake's sign-in:
//   - the authorization page redirects with a code for a PKCE request and refuses others.
//   - the code trades once for tokens with its verifier.
//   - a refresh token works once.
func TestFakeSignIn(t *testing.T) {
	t.Parallel()

	fake := New(t, nil)
	client := fake.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	sum := sha256.Sum256([]byte("verifier"))
	query := url.Values{
		"client_id": {ClientID}, "redirect_uri": {"http://127.0.0.1:8765/callback"}, "response_type": {"code"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
		"state": {"s"},
	}

	status, _, header := send(t, client, get(t, fake.AuthorizeURL()+"?"+query.Encode(), ""))
	require.Equal(t, http.StatusFound, status)

	back, err := url.Parse(header.Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "s", back.Query().Get("state"))

	for _, bad := range []string{"client_id", "redirect_uri", "code_challenge"} {
		broken := url.Values{}
		maps.Copy(broken, query)

		broken.Set(bad, "x")
		if bad == "code_challenge" {
			broken.Set("code_challenge_method", "plain")
		}

		status, _, _ = send(t, client, get(t, fake.AuthorizeURL()+"?"+broken.Encode(), ""))
		assert.Equal(t, http.StatusBadRequest, status, bad)
	}

	form := url.Values{
		"grant_type": {"authorization_code"}, "client_id": {ClientID}, "client_secret": {ClientSecret},
		"code": {back.Query().Get("code")}, "code_verifier": {"verifier"}, "redirect_uri": {query.Get("redirect_uri")},
	}

	status, body, _ := send(t, client, post(t, fake, form))
	require.Equal(t, http.StatusOK, status)

	var tokens map[string]any

	require.NoError(t, json.Unmarshal([]byte(body), &tokens))
	assert.Equal(t, fake.Refresh(), tokens["refresh_token"])

	status, _, _ = send(t, client, post(t, fake, form))
	assert.Equal(t, http.StatusBadRequest, status, "a code trades once")

	renew := url.Values{
		"grant_type": {"refresh_token"}, "client_id": {ClientID}, "client_secret": {ClientSecret},
		"refresh_token": {fake.Refresh()},
	}

	status, _, _ = send(t, client, post(t, fake, renew))
	require.Equal(t, http.StatusOK, status)

	status, body, _ = send(t, client, post(t, fake, renew))
	assert.Equal(t, http.StatusBadRequest, status, "a refresh token works once")
	assert.Contains(t, body, "invalid_grant")
	assert.Equal(t, 1, fake.Refreshes())

	renew.Set("grant_type", "password")
	status, _, _ = send(t, client, post(t, fake, renew))
	assert.Equal(t, http.StatusBadRequest, status)

	renew.Set("client_secret", "wrong")
	status, _, _ = send(t, client, post(t, fake, renew))
	assert.Equal(t, http.StatusUnauthorized, status)

	fake.Change(func(opts *Options) { opts.Deny, opts.MessageShape = true, true })

	status, _, header = send(t, client, get(t, fake.AuthorizeURL()+"?"+query.Encode(), ""))
	require.Equal(t, http.StatusFound, status)
	assert.Contains(t, header.Get("Location"), "error=access_denied")

	status, body, _ = send(t, client, post(t, fake, form))
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Contains(t, body, `"message":"invalid_grant"`)
}

// TestFakeAPI covers the fake's API:
//   - a token is needed.
//   - listings page with cursors.
//   - the streams answer names links that redirect to the CDN.
//   - a blocked track's streams are refused.
//   - the CDN refuses a token.
//   - HTTP 429 answers every request when asked.
//
// A playlist has its dates in the API's format.
func TestFakeAPI(t *testing.T) {
	t.Parallel()

	fake := New(t, &Options{PageSize: 1})
	client := fake.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	access := AccessPrefix + "1"

	fake.Issue()

	status, _, _ := send(t, client, get(t, fake.apiURL()+"/me", ""))
	assert.Equal(t, http.StatusUnauthorized, status)

	status, body, _ := send(t, client, get(t, fake.apiURL()+"/me/playlists?limit=5", access))
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, "next_href")
	assert.Contains(t, body, `"created_at":"2026/01/01 10:00:00 +0000"`, "the API writes its dates so")
	assert.Contains(t, body, `"last_modified":"2026/03/01 10:00:00 +0000"`)

	for _, path := range []string{
		"/me", "/me/likes/tracks", "/me/reposts/tracks", "/tracks?q=night", "/playlists?q=road",
		"/playlists/" + PlaylistURN(RoadTrip), "/playlists/" + PlaylistURN(RoadTrip) + "/tracks",
		"/tracks/" + TrackURN(NightDrive),
	} {
		status, _, _ = send(t, client, get(t, fake.apiURL()+path, access))
		assert.Equal(t, http.StatusOK, status, path)
	}

	for _, path := range []string{
		"/playlists/" + PlaylistURN(999), "/playlists/" + PlaylistURN(999) + "/tracks", "/tracks/" + TrackURN(999),
		"/tracks/" + TrackURN(999) + "/streams", "/tracks/" + TrackURN(LockedAway) + "/streams/aac160/hls",
		"/tracks/" + TrackURN(NightDrive) + "/streams/mp3/dash",
	} {
		status, _, _ = send(t, client, get(t, fake.apiURL()+path, access))
		assert.Equal(t, http.StatusNotFound, status, path)
	}

	status, _, _ = send(t, client, get(t, fake.apiURL()+"/tracks/"+TrackURN(LockedAway)+"/streams", access))
	assert.Equal(t, http.StatusForbidden, status)

	status, body, _ = send(t, client, get(t, fake.apiURL()+"/tracks/"+TrackURN(NightDrive)+"/streams", access))
	require.Equal(t, http.StatusOK, status)

	var links map[string]string

	require.NoError(t, json.Unmarshal([]byte(body), &links))
	assert.Len(t, links, 2)

	for _, link := range links {
		linkStatus, _, header := send(t, client, get(t, link, access))
		require.Equal(t, http.StatusFound, linkStatus)

		cdn := header.Get("Location")
		assert.Contains(t, cdn, Signature)

		cdnStatus, _, _ := send(t, client, get(t, cdn, ""))
		assert.Equal(t, http.StatusOK, cdnStatus)
	}

	status, _, _ = send(t, client, get(t, fake.cdnURL()+"/media/preview/track.mp3", access))
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, 1, fake.Leaks())

	for _, path := range []string{"/media/mp3/none.mp3", "/media/x", "/nothing"} {
		status, _, _ = send(t, client, get(t, fake.cdnURL()+path, ""))
		assert.Equal(t, http.StatusNotFound, status, path)
	}

	assert.NotEmpty(t, fake.CDNCalls())
	assert.NotEmpty(t, fake.Calls())
	assert.NotEmpty(t, fake.URL())

	fake.Change(func(opts *Options) { opts.RateLimited, opts.Direct = true, true })

	status, _, _ = send(t, client, get(t, fake.apiURL()+"/me", access))
	assert.Equal(t, http.StatusTooManyRequests, status)
	assert.Equal(t, fake.URL(), fake.apiURL())
	assert.True(t, strings.HasPrefix(fake.AuthorizeURL(), fake.URL()))

	resp, err := client.Do(get(t, "http://127.0.0.1:1/", ""))
	if err == nil {
		_ = resp.Body.Close()
	}

	require.Error(t, err, "a host that is not SoundCloud's goes out as it is")
}
