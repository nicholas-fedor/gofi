// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// TestThumb covers downloading an album's thumbnail from the fake server. The server refuses a
// token in the URL and a request that does not accept images, and answers 404 for a track.
func TestThumb(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})
	server := newFakeServer(t, fake)

	img, err := server.Thumb(t.Context(), "320")
	require.NoError(t, err)
	assert.Equal(t, httpx.Image{Type: "image/png", Data: plextest.Thumb("320")}, img)

	_, err = server.Thumb(t.Context(), "330")
	require.ErrorIs(t, err, ErrNotFound)
}

// TestThumbFailures covers a key that is not a Plex key, which sends no request. It also covers a
// refused token and a server that returns a document in place of the image.
func TestThumbFailures(t *testing.T) {
	t.Parallel()

	_, err := refusingServer(t).Thumb(t.Context(), "../32")
	require.ErrorIs(t, err, errBadKey)

	_, err = cannedServer(t, statusTokenExpired, "").Thumb(t.Context(), "320")
	require.ErrorIs(t, err, ErrExpired)

	_, err = cannedServer(t, http.StatusOK, `{"MediaContainer":{}}`).Thumb(t.Context(), "320")
	require.EqualError(t, err, `library/metadata/320/thumb: the server did not send an image: "application/json"`)
	assert.NotContains(t, err.Error(), testServerToken, "the token stays out of errors")
}

// TestImage covers downloading a playlist's composite at the path the listing gave, and 404 for
// a playlist the server does not have.
func TestImage(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{2, 0}))
	key, composite := plextest.Playlist("3")

	img, err := server.Image(t.Context(), composite)
	require.NoError(t, err)
	assert.Equal(t, httpx.Image{Type: "image/png", Data: plextest.Thumb(key)}, img)

	_, err = server.Image(t.Context(), "/playlists/95/composite/1700000000")
	require.ErrorIs(t, err, ErrNotFound)
}

// TestImageSegments covers the paths that Image accepts and the ones it refuses before any
// request. The refusals show that a path from a listing cannot make gofi request anything else
// on the server.
func TestImageSegments(t *testing.T) {
	t.Parallel()

	// tests lists each path and its segments, or nil for a refused one.
	tests := []struct {
		// path is the image's server path.
		path string
		// want is its segments, or nil.
		want []string
	}{
		{path: "/playlists/12/composite/1700000000", want: []string{"playlists", "12", "composite", "1700000000"}},
		{path: "/library/metadata/12/thumb/17", want: []string{"library", "metadata", "12", "thumb", "17"}},
		{path: "/library/metadata/12/composite/17", want: []string{"library", "metadata", "12", "composite", "17"}},
		{path: "/playlists/12/composite/../../identity"},
		{path: "/playlists/12/items/1"},
		{path: "/library/metadata/12/art/17"},
		{path: "/library/sections/12/thumb/17"},
		{path: "https://elsewhere.example/playlists/12/composite/1"},
		{path: "/playlists/x/composite/1"},
		{path: ""},
	}

	for _, tt := range tests {
		got, err := imageSegments(tt.path)
		if tt.want == nil {
			require.ErrorIs(t, err, errBadKey, tt.path)

			continue
		}

		require.NoError(t, err, tt.path)
		assert.Equal(t, tt.want, got)
	}

	_, err := refusingServer(t).Image(t.Context(), "/identity")
	require.ErrorIs(t, err, errBadKey)
}
