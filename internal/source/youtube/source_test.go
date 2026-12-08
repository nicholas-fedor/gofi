// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/signin"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// TestMain runs the test binary as the fake yt-dlp when a test's runner starts it as one, so no
// test runs the real yt-dlp or reaches YouTube.
// Otherwise it runs the tests away from the real home directory and browser profiles.
func TestMain(m *testing.M) {
	if code, faking := ytdlptest.AnswerRun(); faking {
		os.Exit(code)
	}

	os.Exit(dirstest.RunIsolated(m))
}

// TestOpen covers playing a video. yt-dlp resolves it once, and gofi fetches the file itself in
// ranges with the format's headers. The stream is named so ffmpeg decodes it. It starts at 0 and
// lasts the video's length. The signed URL is in no argument of any run.
func TestOpen(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveOutput(t, "webm", len(data))})

	stream, err := newTestSource(t, yt, server).Open(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	assert.Equal(t, audio.CodecWebM, stream.Codec)
	assert.Zero(t, stream.Start)
	assert.Equal(t, testLength, stream.Length)
	assert.Nil(t, stream.Redial)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data, got))

	for _, run := range yt.Runs(t) {
		assert.NotContains(t, strings.Join(run, " "), "googlevideo", "argv never carries the media URL")
	}
}

// TestOpenFails covers a ref that is no video ID, a failed resolve, and an open whose context
// ends while the first range is asked for.
func TestOpenFails(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "", Exit: 1, Stderr: "ERROR: [youtube] dQw4w9WgXcQ: Private video\n"})
	src := newTestSource(t, yt, nil)

	_, err := src.Open(t.Context(), "../etc")
	require.ErrorContains(t, err, "not a YouTube video or playlist ID")

	_, err = src.Open(t.Context(), "dQw4w9WgXcQ")
	require.ErrorIs(t, err, ytdlp.ErrUnavailable)

	_, err = src.OpenAt(t.Context(), "dQw4w9WgXcQ", 1)
	require.ErrorIs(t, err, ytdlp.ErrUnavailable)
	assert.Len(t, yt.Runs(t), 1, "a video marked unavailable opens and seeks without yt-dlp")

	data := audioFixture(t, "dash.webm")
	blocked := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveOutput(t, "webm", len(data))})

	ctx, cancel := context.WithCancel(t.Context())
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		cancel()

		return nil, context.Canceled
	})}

	anonymous := youtubelogin.Login{Cookies: nil, Channel: "", Google: false}

	_, err = newService(blocked.Runner(), client, testKey, anonymous, Endpoints{}).Open(ctx, "dQw4w9WgXcQ")
	require.ErrorIs(t, err, context.Canceled)
}

// TestBrowse covers browsing without an account. The albums are empty in the one order a YouTube
// source lists, and so are the playlists. A playlist's videos list as an album's tracks. A YouTube
// source lists no artists or tracks of its own in any mode, since yt-dlp cannot read YouTube
// Music's library.
func TestBrowse(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--flat-playlist", Cat: fixturePath(t, "playlist.json")})
	src := newTestSource(t, yt, nil)

	albums, err := src.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: catalog.SortAdded})
	require.NoError(t, err)
	assert.Empty(t, albums.Items)
	assert.Zero(t, albums.Total)

	_, err = src.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: catalog.SortName})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)

	var browser source.Browser = src

	_, listsArtists := browser.(source.ArtistBrowser)
	_, listsTracks := browser.(source.TrackBrowser)

	assert.False(t, listsArtists, "no source lists artists")
	assert.False(t, listsTracks, "no source lists tracks")

	lists, err := src.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 10, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	assert.Empty(t, lists.Items)

	tracks, err := src.AlbumTracks(t.Context(), "PLfakeNightDriveMix0000000000000001")
	require.NoError(t, err)
	require.Len(t, tracks, 2)
	assert.Equal(t, testKey, tracks[0].Source)

	runs := yt.Runs(t)
	require.Len(t, runs, 1)
	assert.Equal(t, "https://www.youtube.com/playlist?list=PLfakeNightDriveMix0000000000000001", runs[0][len(runs[0])-1])

	_, err = src.PlaylistTracks(t.Context(), "dQw4w9WgXcQ")
	require.ErrorContains(t, err, "not a YouTube video or playlist ID")
}

// TestDescribe covers the check of the Sources view's test: yt-dlp runs and names its version.
func TestDescribe(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--version", Stdout: "2026.08.19\n"})

	software, err := newTestSource(t, yt, nil).describe(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "yt-dlp 2026.08.19", software)

	broken := ytdlptest.New(t, ytdlptest.Rule{Match: "", Exit: 1})

	_, err = newTestSource(t, broken, nil).describe(t.Context())
	require.Error(t, err)
}

// TestConnect covers building the source of each kind of account:
//   - one with no account or with cookies opens no secrets store.
//   - a Google account reads its client and refresh token.
//   - one whose credentials are missing or whose store is unavailable needs signing in again.
//   - one that records what gofi does not know cannot be built.
func TestConnect(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	runner := ytdlptest.New(t).Runner()

	anonymous := accounts.Account{ID: 3, Kind: accounts.KindYouTube, Name: "yt", URL: links.Home}

	src, err := connect(ctx, nil, &anonymous, runner, http.DefaultClient, Endpoints{})
	require.NoError(t, err)
	assert.True(t, src.currentLogin().Anonymous())
	assert.Equal(t, "youtube:3", src.key)

	cookies := cookieAccount()

	src, err = connect(ctx, nil, &cookies, runner, http.DefaultClient, Endpoints{})
	require.NoError(t, err)
	args, err := src.args()
	require.NoError(t, err)
	assert.Equal(t, ytdlp.Cookies(testCookies), args, "a profile no profiles.ini names goes as it is")

	googled := googleAccount()
	creds := googleStore(t, &googled)

	src, err = connect(ctx, creds, &googled, runner, http.DefaultClient, Endpoints{})
	require.NoError(t, err)
	assert.NotNil(t, src.session)

	_, err = connect(ctx, nil, &googled, runner, http.DefaultClient, Endpoints{})
	require.ErrorIs(t, err, secrets.ErrUnavailable)

	require.NoError(t, creds.Delete(ctx, secrets.Item(googled.ID, signin.FieldRefreshToken)))

	_, err = connect(ctx, creds, &googled, runner, http.DefaultClient, Endpoints{})
	require.ErrorIs(t, err, source.ErrSignIn)
	require.ErrorIs(t, err, secrets.ErrNotFound)

	unknown := accounts.Account{ID: 4, Kind: accounts.KindYouTube, Name: "yt", Extra: map[string]string{"mode": "x"}}

	_, err = connect(ctx, nil, &unknown, runner, http.DefaultClient, Endpoints{})
	require.ErrorContains(t, err, "the YouTube source records a sign-in gofi does not know")

	assert.Equal(t, "1 playlist", playlistCount(1))
}

// offHost is how a pinned client words an address off the hosts it may connect to.
const offHost = "refused an address off the hosts the service serves its media from"

// TestMediaClientPinned covers the client the source fetches audio with: it reaches YouTube's
// media hosts over https and refuses any other address before anything is sent, as a redirect
// could name. The end-to-end tests' loopback media is reached only when the endpoints allow it.
func TestMediaClientPinned(t *testing.T) {
	t.Parallel()

	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusPartialContent, Body: http.NoBody, Request: req}, nil
	})}
	anonymous := youtubelogin.Login{Cookies: nil, Channel: "", Google: false}

	// get requests an address through a source's media client.
	get := func(src *service, target string) error {
		resp, err := src.media.Get(t.Context(), &resolve.Audio{URL: target, Header: http.Header{}}, 0, 0)
		if err == nil {
			_ = resp.Body.Close()
		}

		return err
	}

	src := newService(ytdlptest.New(t).Runner(), client, testKey, anonymous, Endpoints{Google: "", LoopbackMedia: false})

	require.NoError(t, get(src, "https://rr3---sn-abc.googlevideo.com/videoplayback"))
	require.EqualError(t, get(src, "https://media.example/videoplayback"),
		`request audio: Get "https://media.example": `+offHost+": media.example")
	require.EqualError(t, get(src, "http://127.0.0.1:8080/media"),
		`request audio: Get "http://127.0.0.1:8080": `+offHost+": 127.0.0.1")

	loopback := newService(ytdlptest.New(t).Runner(), client, testKey, anonymous, Endpoints{Google: "", LoopbackMedia: true})
	require.NoError(t, get(loopback, "http://127.0.0.1:8080/media"))
}

// TestSourceArgs covers the argument lists of a source reading a sign-in's cookies, as the
// browser's places resolve them. A browser profile that cannot be found fails every run. The
// argument lists of a source with no cookies have no cookie option.
func TestSourceArgs(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		cookies browsers.Cookies
		want    string
	}{
		{name: "a browser yt-dlp finds itself", cookies: browsers.Cookies{Browser: "vivaldi", Profile: ""}, want: "vivaldi"},
		{
			name: "a named profile", cookies: browsers.Cookies{Browser: "chrome", Profile: "Profile 1"},
			want: "chrome:Profile 1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			src := &service{login: youtubelogin.Login{Cookies: &tc.cookies, Channel: "", Google: false}, where: browsers.System()}

			args, err := src.args()
			require.NoError(t, err)
			assert.Equal(t, ytdlp.Cookies(tc.want), args)
			assertCookies(t, args.Search("night drive", 1), tc.want)
		})
	}

	missing := browsers.Cookies{Browser: "zen", Profile: "Gaming"}
	src := &service{login: youtubelogin.Login{Cookies: &missing, Channel: "", Google: false}, where: browsers.System()}

	_, err := src.args()
	require.ErrorContains(t, err, "no browser profile found")

	src = &service{login: youtubelogin.Login{Cookies: nil, Channel: "", Google: false}}

	args, err := src.args()
	require.NoError(t, err)
	assert.Equal(t, ytdlp.Args{}, args)
	assert.NotContains(t, args.Search("night drive", 1), "--cookies-from-browser")
}

// TestResolverCookies covers the resolver of each source reading the account's cookies. For a
// cookie account that Connect builds, an age-restricted video resolves without the cookies
// first, then with the account's browser and profile. A source with no account never reads them.
func TestResolverCookies(t *testing.T) {
	t.Parallel()

	refusal := "ERROR: [youtube] dQw4w9WgXcQ: Sign in to confirm your age. This video may be inappropriate " +
		"for some users.\n"

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "--cookies-from-browser", Stdout: youtubetest.ResolveOutput(t, "webm", 4096)},
		ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: refusal},
	)

	_, _, err := newCookieSource(t, yt, nil).resolver.Format(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)

	runs := yt.Runs(t)
	require.Len(t, runs, 2)
	assert.NotContains(t, runs[0], "--cookies-from-browser", "the first resolve reads no cookies")
	assertCookies(t, runs[1], testCookies)

	anonymous := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: refusal})

	_, _, err = newTestSource(t, anonymous, nil).resolver.Format(t.Context(), "dQw4w9WgXcQ")
	require.Error(t, err)

	runs = anonymous.Runs(t)
	require.Len(t, runs, 1, "a source with no account has no cookies to resolve with")
	assert.NotContains(t, runs[0], "--cookies-from-browser")
}
