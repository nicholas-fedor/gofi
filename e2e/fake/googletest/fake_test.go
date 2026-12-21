// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package googletest

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// call sends a request to the fake through its client and decodes the answer.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//   - method: GET or POST.
//   - target: the address, on any host.
//   - form: the form of a POST, or nil.
//   - access: the access token to send, or "".
//
// Returns:
//   - int: the status.
//   - map[string]any: the answer.
func call(t *testing.T, fake *Fake, method, target string, form url.Values, access string) (int, map[string]any) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, target, strings.NewReader(form.Encode()))
	require.NoError(t, err)

	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}

	resp, err := fake.Client().Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	var body map[string]any

	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))

	return resp.StatusCode, body
}

// TestFakeSignIn covers the fake's sign-in:
//   - the code, a check that approves it, and a renewal.
//   - the refusals of a wrong scope, a wrong device code, a revoked refresh token, and an unknown
//     grant.
//   - the hosts the requests named.
func TestFakeSignIn(t *testing.T) {
	t.Parallel()

	fake := New(t, &Options{Channel: "nick"})
	client := url.Values{"client_id": {ClientID}, "client_secret": {ClientSecret}}

	status, body := call(t, fake, http.MethodPost, "https://oauth2.googleapis.com/device/code",
		url.Values{"client_id": {ClientID}, "scope": {scope}}, "")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, UserCode, body["user_code"])

	status, body = call(t, fake, http.MethodPost, "https://oauth2.googleapis.com/device/code",
		url.Values{"client_id": {ClientID}, "scope": {"email"}}, "")
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_scope", body["error"])

	form := func(extra url.Values) url.Values {
		merged := url.Values{}
		maps.Copy(merged, client)

		maps.Copy(merged, extra)

		return merged
	}

	status, body = call(t, fake, http.MethodPost, "https://oauth2.googleapis.com/token",
		form(url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {"x"}}), "")
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_grant", body["error"])

	status, body = call(t, fake, http.MethodPost, "https://oauth2.googleapis.com/token",
		form(url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {DeviceCode}}),
		"")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, RefreshToken, body["refresh_token"])

	status, _ = call(t, fake, http.MethodPost, "https://oauth2.googleapis.com/token",
		form(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {RefreshToken}}), "")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, 2, fake.Issued())

	fake.Change(func(opts *Options) { opts.Revoked = true })

	status, body = call(t, fake, http.MethodPost, "https://oauth2.googleapis.com/token",
		form(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {RefreshToken}}), "")
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_grant", body["error"])

	status, body = call(t, fake, http.MethodPost, "https://oauth2.googleapis.com/token",
		form(url.Values{"grant_type": {"password"}}), "")
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "unsupported_grant_type", body["error"])

	assert.Contains(t, fake.Hosts(), "oauth2.googleapis.com")
	assert.Len(t, fake.Calls(), 7)
}

// TestFakeLibrary covers the fake's library:
//   - a refused token.
//   - the channel.
//   - the playlists by ID and by page.
//   - a playlist's videos and their lengths.
//   - the answers for a missing playlist and an unknown resource.
func TestFakeLibrary(t *testing.T) {
	t.Parallel()

	fake := New(t, &Options{Channel: "nick", Playlists: 3, Items: 2})
	api := "https://www.googleapis.com/youtube/v3/"

	status, _ := call(t, fake, http.MethodGet, api+"channels?mine=true", nil, "ya29.wrong")
	assert.Equal(t, http.StatusUnauthorized, status)

	fake.mu.Lock()
	access := fake.issue()
	fake.mu.Unlock()

	_, body := call(t, fake, http.MethodGet, api+"channels?mine=true", nil, access)
	assert.Len(t, body["items"], 1)

	_, body = call(t, fake, http.MethodGet, api+"playlists?id=LM,LL,PLfake0001,PLnone", nil, access)
	assert.Len(t, body["items"], 3)

	_, body = call(t, fake, http.MethodGet, api+"playlists?mine=true&maxResults=2", nil, access)
	assert.Len(t, body["items"], 2)
	assert.Equal(t, "page-2", body["nextPageToken"])

	_, body = call(t, fake, http.MethodGet, api+"playlists?mine=true&pageToken=page-2", nil, access)
	assert.Len(t, body["items"], 1)

	for _, playlist := range []string{LikedMusic, LikedVideos, PlaylistID(2)} {
		_, body = call(t, fake, http.MethodGet, api+"playlistItems?playlistId="+playlist, nil, access)
		assert.Len(t, body["items"], 2, playlist)
	}

	status, _ = call(t, fake, http.MethodGet, api+"playlistItems?playlistId=PLfake0009", nil, access)
	assert.Equal(t, http.StatusNotFound, status)

	_, body = call(t, fake, http.MethodGet, api+"videos?id="+VideoID(1, 1), nil, access)
	assert.Len(t, body["items"], 1)

	status, _ = call(t, fake, http.MethodGet, api+"search?q=x", nil, access)
	assert.Equal(t, http.StatusNotFound, status)

	fake.Change(func(opts *Options) { opts.Quota = true })

	status, _ = call(t, fake, http.MethodGet, api+"channels?mine=true", nil, access)
	assert.Equal(t, http.StatusForbidden, status)

	fake.DropAccess()

	status, _ = call(t, fake, http.MethodGet, api+"channels?mine=true", nil, access)
	assert.Equal(t, http.StatusUnauthorized, status)
}

// TestFakeURL covers reaching the fake by its own address with an ordinary client.
func TestFakeURL(t *testing.T) {
	t.Parallel()

	fake := New(t, &Options{Channel: "nick"})
	form := url.Values{"client_id": {ClientID}, "scope": {scope}}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, fake.URL()+"/device/code",
		strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.True(t, strings.HasPrefix(fake.URL(), "http://127.0.0.1:"))
}
