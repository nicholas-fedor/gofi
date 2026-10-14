// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// TestOpen covers playing a video: yt-dlp resolves it once, gofi fetches the file itself in
// ranges with the format's headers, and the stream is named so ffmpeg decodes it, starts at 0
// and lasts the video's length. No argument of any run carries the signed URL.
func TestOpen(t *testing.T) {
	t.Parallel()

	data := fixture(t, "dash.webm")
	server := newMediaServer(t, data)
	yt := newFake(t, fakeRule{Match: "--print", Stdout: resolveOutput(t, "webm", len(data), false)})

	stream, err := newTestSource(t, yt, server).Open(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	assert.Equal(t, "youtube.webm", stream.Name)
	assert.Zero(t, stream.Start)
	assert.Equal(t, testLength, stream.Length)
	assert.Nil(t, stream.Redial)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data, got))

	for _, run := range yt.runs(t) {
		assert.NotContains(t, strings.Join(run, " "), "googlevideo", "argv never carries the media URL")
	}
}

// TestOpenFallsBack covers the two times yt-dlp downloads the audio instead of gofi: a URL that
// needs cookies, and a first range YouTube refuses, which goes straight to the download since
// the URL was just resolved. Either takes two runs, the resolve and the download, which keeps to
// the resolved format and passes only the watch page.
func TestOpenFallsBack(t *testing.T) {
	t.Parallel()

	for name, cookies := range map[string]bool{"cookies": true, "refused": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			data := fixture(t, "dash.webm")
			server := newMediaServer(t, data)
			server.refuse("1", http.StatusForbidden)

			yt := newFake(t,
				fakeRule{Match: "--print", Stdout: resolveOutput(t, "webm", len(data), cookies)},
				fakeRule{Match: "--output - --", Cat: fixturePath(t, "dash.webm")},
			)

			stream, err := newTestSource(t, yt, server).Open(t.Context(), "dQw4w9WgXcQ")
			require.NoError(t, err)

			t.Cleanup(func() { _ = stream.Body.Close() })

			got, err := io.ReadAll(stream.Body)
			require.NoError(t, err)
			assert.True(t, bytes.Equal(data, got))

			runs := yt.runs(t)
			require.Len(t, runs, 2, "the resolve, then the download")

			pipe := runs[1]
			assert.Equal(t, "251", pipe[slices.Index(pipe, "--format")+1])
			assert.Equal(t, []string{"--output", "-", "--", "https://www.youtube.com/watch?v=dQw4w9WgXcQ"},
				pipe[len(pipe)-4:])
		})
	}
}

// TestOpenFails covers a ref that is no video ID, a failed resolve, and an open whose context
// ends while the first range is asked for.
func TestOpenFails(t *testing.T) {
	t.Parallel()

	yt := newFake(t, fakeRule{Match: "", Exit: 1, Stderr: "ERROR: [youtube] dQw4w9WgXcQ: Private video\n"})
	src := newTestSource(t, yt, nil)

	_, err := src.Open(t.Context(), "../etc")
	require.ErrorIs(t, err, ErrBadRef)

	_, err = src.Open(t.Context(), "dQw4w9WgXcQ")
	require.ErrorIs(t, err, ErrUnavailable)

	_, err = src.OpenAt(t.Context(), "dQw4w9WgXcQ", 1)
	require.ErrorIs(t, err, ErrUnavailable)

	data := fixture(t, "dash.webm")
	blocked := newFake(t, fakeRule{Match: "--print", Stdout: resolveOutput(t, "webm", len(data), false)})

	ctx, cancel := context.WithCancel(t.Context())
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		cancel()

		return nil, context.Canceled
	})}

	_, err = New(blocked.runner(), client, testKey).Open(ctx, "dQw4w9WgXcQ")
	require.ErrorIs(t, err, context.Canceled)
}

// TestBrowse covers browsing without an account: no albums in the one order a YouTube source
// lists, no playlists, and a playlist's videos as an album's tracks. A YouTube source lists no
// artists or tracks of its own in any mode, since yt-dlp cannot read YouTube Music's library.
func TestBrowse(t *testing.T) {
	t.Parallel()

	yt := newFake(t, fakeRule{Match: "--flat-playlist", Cat: fixturePath(t, "playlist.json")})
	src := newTestSource(t, yt, nil)

	albums, err := src.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: sources.SortAdded})
	require.NoError(t, err)
	assert.Empty(t, albums.Items)
	assert.Zero(t, albums.Total)

	_, err = src.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: sources.SortName})
	require.ErrorIs(t, err, sources.ErrUnsupportedSort)

	var browser sources.Browser = src

	_, listsArtists := browser.(sources.ArtistBrowser)
	_, listsTracks := browser.(sources.TrackBrowser)

	assert.False(t, listsArtists, "no source lists artists")
	assert.False(t, listsTracks, "no source lists tracks")

	lists, err := src.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)
	assert.Empty(t, lists.Items)

	tracks, err := src.AlbumTracks(t.Context(), "PLfakeNightDriveMix0000000000000001")
	require.NoError(t, err)
	require.Len(t, tracks, 2)
	assert.Equal(t, testKey, tracks[0].Source)

	runs := yt.runs(t)
	require.Len(t, runs, 1)
	assert.Equal(t, "https://www.youtube.com/playlist?list=PLfakeNightDriveMix0000000000000001", runs[0][len(runs[0])-1])

	_, err = src.PlaylistTracks(t.Context(), "dQw4w9WgXcQ")
	require.ErrorIs(t, err, ErrBadRef)
}

// TestDescribe covers the check of the Sources view's test: yt-dlp runs and names its version.
func TestDescribe(t *testing.T) {
	t.Parallel()

	yt := newFake(t, fakeRule{Match: "--version", Stdout: "2026.08.19\n"})

	software, err := newTestSource(t, yt, nil).Describe(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "yt-dlp 2026.08.19", software)

	broken := newFake(t, fakeRule{Match: "", Exit: 1})

	_, err = newTestSource(t, broken, nil).Describe(t.Context())
	require.Error(t, err)
}

// TestConnect covers building the source of each kind of account: one with no account or with
// cookies opens no secrets store, a Google account reads its client and refresh token, and one
// whose credentials are missing or whose store is unavailable needs signing in again, while one
// that records what gofi does not know cannot be built.
func TestConnect(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	runner := newFake(t).runner()

	anonymous := accounts.Account{ID: 3, Kind: accounts.KindYouTube, Name: "yt", URL: Home}

	src, err := Connect(ctx, nil, &anonymous, runner, http.DefaultClient)
	require.NoError(t, err)
	assert.Equal(t, ModeNone, src.Login().Mode)
	assert.Equal(t, "youtube:3", src.key)

	cookies := cookieAccount()

	src, err = Connect(ctx, nil, &cookies, runner, http.DefaultClient)
	require.NoError(t, err)
	args, err := src.args()
	require.NoError(t, err)
	assert.Equal(t, []string{"--cookies-from-browser", testCookies}, args.cookies, "a profile no profiles.ini names goes as it is")

	googled := googleAccount()
	creds := googleStore(t, &googled)

	src, err = Connect(ctx, creds, &googled, runner, http.DefaultClient)
	require.NoError(t, err)
	assert.NotNil(t, src.session)

	_, err = Connect(ctx, nil, &googled, runner, http.DefaultClient)
	require.ErrorIs(t, err, secrets.ErrUnavailable)

	require.NoError(t, creds.Delete(ctx, secrets.Item(googled.ID, FieldRefreshToken)))

	_, err = Connect(ctx, creds, &googled, runner, http.DefaultClient)
	require.ErrorIs(t, err, remote.ErrSignIn)
	require.ErrorIs(t, err, secrets.ErrNotFound)

	unknown := accounts.Account{ID: 4, Kind: accounts.KindYouTube, Name: "yt", Extra: map[string]string{"mode": "x"}}

	_, err = Connect(ctx, nil, &unknown, runner, http.DefaultClient)
	require.ErrorIs(t, err, ErrBadLogin)

	assert.Equal(t, "1 playlist", playlistCount(1))
	require.NoError(t, signedOut(nil))
}
