// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// artCase is one album whose cover a test fetches, and what the fetch gives.
type artCase struct {
	// wantErr is the failure the fetch matches, or nil.
	wantErr error
	// album is the album's Ref.
	album string
	// wantType is the media type of the cover on success.
	wantType string
	// want is the cover on success.
	want []byte
	// noArt reports whether the failure says the album has no cover art.
	noArt bool
}

// checkArt fetches the cover of each case's album from fetcher and checks the result.
//
// Parameters:
//   - t: the test.
//   - fetcher: the server.
//   - cases: the albums and what each fetch gives.
func checkArt(t *testing.T, fetcher sources.ArtFetcher, cases []artCase) {
	t.Helper()

	for _, tt := range cases {
		body, mediaType, err := fetcher.Art(t.Context(), tt.album)

		if tt.wantErr != nil {
			require.ErrorIs(t, err, tt.wantErr, tt.album)
			assert.Equal(t, tt.noArt, errors.Is(err, sources.ErrNoArt), tt.album)
			assert.Nil(t, body, tt.album)

			continue
		}

		require.NoError(t, err, tt.album)

		cover, err := io.ReadAll(body)
		require.NoError(t, err)
		require.NoError(t, body.Close())
		assert.Equal(t, tt.want, cover, tt.album)
		assert.Equal(t, tt.wantType, mediaType, tt.album)
	}
}

// TestSubsonicArt covers an album's cover through getCoverArt at [sources.ArtSize] pixels, read whole so it
// outlives the call's timeout, and the server's not found error and an empty image as no
// cover art.
func TestSubsonicArt(t *testing.T) {
	t.Parallel()

	server, count := subsonicBrowser(t, subsonicCatalog{albums: 2})

	checkArt(t, server, []artCase{
		{album: "al1", want: fakeCover("al1"), wantType: "image/png"},
		{album: "al9", wantErr: subsonic.ErrNotFound, noArt: true},
		{album: "empty", wantErr: httpx.ErrEmptyImage, noArt: true},
	})
	assert.Equal(t, 3, count.calls("/rest/getCoverArt"))
}

// TestJellyfinArt covers an album's primary image at most [sources.ArtSize] pixels a side, and a 404 or an
// empty ID as no cover art.
func TestJellyfinArt(t *testing.T) {
	t.Parallel()

	server, count := jellyfinBrowser(t, jellyfinCatalog{albums: 2}, jellyfinToken)

	checkArt(t, server, []artCase{
		{album: "j1", want: fakeCover("j1"), wantType: "image/jpeg"},
		{album: "j5", wantErr: jellyfin.ErrNotFound, noArt: true},
		{album: "", wantErr: jellyfin.ErrNotFound, noArt: true},
	})
	assert.Equal(t, 2, count.total(), "an empty ID sends no request")
}

// TestPlexArt covers an album's thumbnail, a track without one as no cover art, and a ref that
// is not a Plex key as a failure that sends no request.
func TestPlexArt(t *testing.T) {
	t.Parallel()

	server, count := plexBrowser(t, [2]int{2, 0})

	checkArt(t, server, []artCase{
		{album: "320", want: plextest.Thumb("320"), wantType: "image/png"},
		{album: "330", wantErr: plex.ErrNotFound, noArt: true},
		{album: "../320", wantErr: plex.ErrBadKey, noArt: false},
	})
	assert.Equal(t, 2, count.calls("/library/metadata/320/thumb")+count.calls("/library/metadata/330/thumb"))
}

// TestConnectedArt covers fetching a cover through the server [Connect] returns, which passes
// the image through its sign-in wrapper.
func TestConnectedArt(t *testing.T) {
	t.Parallel()

	fake := httptest.NewServer(http.HandlerFunc(subsonicCatalog{albums: 2}.serve))
	t.Cleanup(fake.Close)

	_, creds, acct := fixture(t, fake.URL)

	server, err := Connect(t.Context(), creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	checkArt(t, server, []artCase{
		{album: "al0", want: fakeCover("al0"), wantType: "image/png"},
		{album: "al7", wantErr: sources.ErrNoArt, noArt: true},
	})
}

// TestPicture covers turning a download into a cover: the image, a missing item or an empty
// image as no cover art, and any other failure passed through as it is.
func TestPicture(t *testing.T) {
	t.Parallel()

	body, mediaType, err := picture(httpx.Image{Type: "image/webp", Data: []byte("RIFF")}, nil)
	require.NoError(t, err)
	assert.Equal(t, "image/webp", mediaType)

	cover, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, "RIFF", string(cover))

	for _, failure := range []error{subsonic.ErrNotFound, jellyfin.ErrNotFound, plex.ErrNotFound, httpx.ErrEmptyImage} {
		_, _, err = picture(httpx.Image{Type: "", Data: nil}, failure)
		require.ErrorIs(t, err, sources.ErrNoArt, failure.Error())
		require.ErrorIs(t, err, failure)
	}

	_, _, err = picture(httpx.Image{Type: "", Data: nil}, httpx.ErrNotImage)
	require.ErrorIs(t, err, httpx.ErrNotImage)
	require.NotErrorIs(t, err, sources.ErrNoArt, "a page in place of an image is worth asking for again")
}
