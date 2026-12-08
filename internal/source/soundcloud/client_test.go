// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
)

// TestGetRenews covers an access token the API refuses:
//   - the call renews it once and asks again.
//   - the renewed refresh token is stored.
//   - an account whose refresh token SoundCloud no longer takes needs signing in again.
func TestGetRenews(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, creds := connected(t, fake)

	var me account

	require.NoError(t, src.api.get(t.Context(), src.api.path(nil, "me"), &me))
	assert.Equal(t, 1, fake.Refreshes())

	fake.DropAccess()

	require.NoError(t, src.api.get(t.Context(), src.api.path(nil, "me"), &me))
	assert.Equal(t, 2, fake.Refreshes(), "a refused token renews once")
	assert.Equal(t, fake.Refresh(), storedRefresh(t, creds))

	fake.Change(func(opts *soundcloudtest.Options) { opts.Revoked = true })
	fake.DropAccess()

	err := src.api.get(t.Context(), src.api.path(nil, "me"), &me)
	require.ErrorIs(t, err, source.ErrSignIn)
	require.ErrorIs(t, err, auth.ErrSignedOut)
	assertNoSecrets(t, err.Error())
}

// TestGetForeign covers an address off the API's host, such as a next page another host names,
// which the account's token never goes to.
func TestGetForeign(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)

	var me account

	err := src.api.get(t.Context(), &url.URL{Scheme: "https", Host: "evil.example", Path: "/me"}, &me)
	require.ErrorIs(t, err, errForeignLink)

	err = src.api.get(t.Context(), &url.URL{Scheme: "http", Host: "api.soundcloud.com", Path: "/me"}, &me)
	require.ErrorIs(t, err, errForeignLink, "plain http is another origin")
	assert.Empty(t, fake.Calls())
}

// TestMedia covers resolving stream links:
//   - one on the API's host redirects to the signed CDN address.
//   - one already on a CDN is taken as it is when it is https on SoundCloud's CDN hosts.
//   - others are refused, an https link on another host among them.
func TestMedia(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)

	target, err := src.api.media(t.Context(),
		"https://api.soundcloud.com/tracks/soundcloud:tracks:1/streams/aac160/hls")
	require.NoError(t, err)
	assert.Equal(t, "cf-media.sndcdn.com", target.Host)
	assert.Equal(t, soundcloudtest.Signature, target.Query().Get("Signature"))

	target, err = src.api.media(t.Context(), "https://cf-hls-media.sndcdn.com/playlist/x.m3u8?Signature=s")
	require.NoError(t, err)
	assert.Equal(t, "cf-hls-media.sndcdn.com", target.Host)

	target, err = src.api.media(t.Context(), "https://playback.media-streaming.soundcloud.cloud/1/aac_160k/x.m3u8")
	require.NoError(t, err)
	assert.Equal(t, "playback.media-streaming.soundcloud.cloud", target.Host)

	for _, foreign := range []string{
		"ftp://cdn.example/x", "https://cdn.example/x.m3u8", "http://cf-hls-media.sndcdn.com/x.m3u8",
		"https://sndcdn.com.example/x.m3u8",
	} {
		_, err = src.api.media(t.Context(), foreign)
		require.ErrorIs(t, err, errForeignLink, foreign)
	}

	_, err = src.api.media(t.Context(), "https://api.soundcloud.com/tracks/soundcloud:tracks:6/streams/aac160/hls")
	require.ErrorIs(t, err, errUnavailable, "a link the API refuses")

	_, err = src.api.media(t.Context(), "https://api.soundcloud.com/me")
	require.ErrorIs(t, err, auth.ErrBadResponse, "an answer that is no redirect")

	_, err = src.api.media(t.Context(), "http://[::1")
	require.ErrorIs(t, err, auth.ErrBadResponse)
}

// TestListQuery covers a listing's first query, with linked_partitioning on and its limit kept
// within the API's.
func TestListQuery(t *testing.T) {
	t.Parallel()

	query := listQuery(500, "access", "playable", "odd")
	assert.Equal(t, "true", query.Get("linked_partitioning"))
	assert.Equal(t, "200", query.Get("limit"))
	assert.Equal(t, "playable", query.Get("access"))
	assert.Equal(t, "1", listQuery(0).Get("limit"))

	_, err := newAPI(fakeHTTP(), nil, "http://[::1")
	require.ErrorIs(t, err, auth.ErrBadResponse)
}

// TestAddresses covers the addresses of SoundCloud itself, and those of a server at a base URL
// with SoundCloud's paths.
func TestAddresses(t *testing.T) {
	t.Parallel()

	ends, api := addresses("")
	assert.Equal(t, auth.Endpoints{Authorize: authorizeURL, Token: tokenURL}, ends)
	assert.Equal(t, apiURL, api)

	ends, api = addresses("http://127.0.0.1:9")
	assert.Equal(t, auth.Endpoints{Authorize: "http://127.0.0.1:9/authorize", Token: "http://127.0.0.1:9/oauth/token"}, ends)
	assert.Equal(t, "http://127.0.0.1:9", api)
}
