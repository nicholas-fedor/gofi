// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ranged"
)

// pixel returns a one-pixel PNG.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []byte: the image.
func pixel(t *testing.T) []byte {
	t.Helper()

	var out bytes.Buffer

	require.NoError(t, png.Encode(&out, image.NewGray(image.Rect(0, 0, 1, 1))))

	return out.Bytes()
}

// splitClient returns a client that sends to the fake Data API for Google's hosts, and to the media server as
// [youtubetest.Redirect] does otherwise.
//
// Parameters:
//   - t: the test.
//   - api: the fake Data API.
//   - media: the media server.
//
// Returns:
//   - *[http.Client]: the client.
func splitClient(t *testing.T, api *googletest.Fake, media *youtubetest.Media) *http.Client {
	t.Helper()

	toGoogle, toMedia := api.Client().Transport, youtubetest.Redirect(t, media.Server()).Transport

	return &http.Client{Transport: httpxtest.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Hostname(), "googleapis.com") {
			return toGoogle.RoundTrip(req)
		}

		return toMedia.RoundTrip(req)
	})}
}

// TestArt covers each video's art:
//   - the largest thumbnail of a video a search listed.
//   - the square cover of a YouTube Music song.
//   - the standard thumbnail of a video gofi has not listed, such as one in a restored queue.
func TestArt(t *testing.T) {
	t.Parallel()

	img := pixel(t)
	server := youtubetest.NewMedia(t, img)
	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "ytsearch", Cat: fixturePath(t, "search.json")},
		ytdlptest.Rule{Match: "--print", Cat: fixturePath(t, "video.json")},
		ytdlptest.Rule{Match: "", Stdout: "{}"},
	)
	src := newTestSource(t, yt, server)

	_, err := src.Search(t.Context(), "night drive", catalog.KindAll, 5)
	require.NoError(t, err)

	_, _, err = src.Link(t.Context(), "https://music.youtube.com/watch?v=Xb1-3_zQ0aA")
	require.NoError(t, err)

	for _, ref := range []string{"nTR4o5Qy9dk", "Xb1-3_zQ0aA", "zzzzzzzzzzz"} {
		body, kind, artErr := src.Art(t.Context(), ref)
		require.NoError(t, artErr, ref)

		got, readErr := io.ReadAll(body)
		require.NoError(t, readErr)
		require.NoError(t, body.Close())

		assert.Equal(t, img, got)
		assert.Equal(t, "image/png", kind)
	}

	assert.Equal(t, []string{
		"/vi/nTR4o5Qy9dk/hq720.jpg", "/fakeCoastlineCover=w544-h544-l90-rj", "/vi/zzzzzzzzzzz/hqdefault.jpg",
	}, server.RequestPaths())
}

// TestArtMissing covers a playlist without a thumbnail, a thumbnail that is gone, and one that
// fails to come.
func TestArtMissing(t *testing.T) {
	t.Parallel()

	server := youtubetest.NewMedia(t, pixel(t))
	server.Refuse("gone", http.StatusNotFound)
	server.Refuse("down", http.StatusServiceUnavailable)

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--playlist-end 1", Stdout: `{"id": "PLfakeNightDriveMix0000000000000001"}`})
	src := newTestSource(t, yt, server)

	_, _, err := src.Art(t.Context(), "PLfakeNightDriveMix0000000000000001")
	require.ErrorIs(t, err, source.ErrNoArt)

	src.thumbs.keep("goneVideo00", []thumbnail{{URL: "https://i.ytimg.com/vi/goneVideo00/x.jpg?sig=gone"}})
	src.thumbs.keep("downVideo00", []thumbnail{{URL: "https://i.ytimg.com/vi/downVideo00/x.jpg?sig=down"}})

	_, _, err = src.Art(t.Context(), "goneVideo00")
	require.ErrorIs(t, err, source.ErrNoArt)

	_, _, err = src.Art(t.Context(), "downVideo00")
	require.ErrorIs(t, err, ranged.ErrRefused)
	require.NotErrorIs(t, err, source.ErrNoArt)
}

// TestArtUnlistedPlaylist covers the art of a playlist the source has not listed since gofi
// started, such as for the videos of a restored queue that came from it.
//
// yt-dlp lists the playlist with its first video alone. The playlist's own thumbnail shows, or else
// the first video's, or else the first video's standard thumbnail, or no art when there is none of
// them or the playlist is gone. Each playlist is looked up once. A failed lookup is tried again, such as one
// of a mix, whose page YouTube does not show.
func TestArtUnlistedPlaylist(t *testing.T) {
	t.Parallel()

	server := youtubetest.NewMedia(t, pixel(t))
	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "PLownThumb", Cat: fixturePath(t, "playlist.json")},
		ytdlptest.Rule{Match: "PLentryThumb", Stdout: `{"id": "PLentryThumb", "entries": [{"_type": "url", ` +
			`"ie_key": "Youtube", "id": "abcdefghijk", "thumbnails": [{"url": ` +
			`"https://i.ytimg.com/vi/abcdefghijk/hq720.jpg", "width": 720, "height": 404}]}]}`},
		ytdlptest.Rule{Match: "PLentryOnly01", Stdout: `{"id": "PLentryOnly01", "entries": [{"_type": "url", ` +
			`"ie_key": "Youtube", "id": "bcdefghijkl"}]}`},
		ytdlptest.Rule{Match: "PLnothing", Stdout: `{"id": "PLnothing", "entries": []}`},
		ytdlptest.Rule{Match: "PLgone", Exit: 1, Stderr: "ERROR: [youtube:tab] PLgone: The playlist does not exist.\n"},
		ytdlptest.Rule{Match: "PLbroken", Exit: 1, Stderr: "ERROR: Unable to download API page\n"},
		ytdlptest.Rule{Match: "RDfakeVideo01", Exit: 1, Stderr: "ERROR: [youtube:tab] RDfakeVideo01: YouTube said: " +
			"This playlist type is unviewable.\n"},
	)
	src := newTestSource(t, yt, server)
	ctx := t.Context()

	for _, ref := range []string{"PLownThumb", "PLentryThumb", "PLentryOnly01", "PLownThumb"} {
		body, _, err := src.Art(ctx, ref)
		require.NoError(t, err, ref)
		require.NoError(t, body.Close())
	}

	assert.Equal(t, []string{
		"/vi/nTR4o5Qy9dk/hqdefault.jpg", "/vi/abcdefghijk/hq720.jpg", "/vi/bcdefghijkl/hqdefault.jpg",
		"/vi/nTR4o5Qy9dk/hqdefault.jpg",
	}, server.RequestPaths())

	runs := yt.Runs(t)
	require.Len(t, runs, 3, "the playlist looked up before is remembered")
	assert.Equal(t, []string{"--playlist-end", "1", "--", links.Home + "/playlist?list=PLownThumb"}, runs[0][len(runs[0])-4:])

	for _, ref := range []string{"PLnothing", "PLgone", "PLnothing", "PLgone"} {
		_, _, err := src.Art(ctx, ref)
		require.ErrorIs(t, err, source.ErrNoArt, ref)
	}

	assert.Len(t, yt.Runs(t), 5, "a playlist with no art is not looked up again")

	for _, ref := range []string{"PLbroken", "RDfakeVideo01", "PLbroken", "RDfakeVideo01"} {
		_, _, err := src.Art(ctx, ref)
		require.Error(t, err, ref)
		require.NotErrorIs(t, err, source.ErrNoArt, ref)
	}

	assert.Len(t, yt.Runs(t), 9, "a failed lookup is tried again")

	_, _, err := src.Art(ctx, "not a ref")
	require.ErrorIs(t, err, source.ErrNoArt)
}

// TestArtUnlistedGoogle covers the art of a playlist a Google account has not listed since gofi
// started. The Data API gives its image, and gofi does not run yt-dlp. A playlist the API does not
// have, such as a mix, is looked up through yt-dlp.
func TestArtUnlistedGoogle(t *testing.T) {
	t.Parallel()

	media := youtubetest.NewMedia(t, pixel(t))
	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 1})
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--playlist-end 1", Cat: fixturePath(t, "playlist.json")})

	acct := googleAccount()

	src, err := connect(t.Context(), googleStore(t, &acct), &acct, yt.Runner(), splitClient(t, api, media), Endpoints{})
	require.NoError(t, err)

	for _, ref := range []string{links.LikedVideos, "RDfakeMix0001"} {
		body, _, artErr := src.Art(t.Context(), ref)
		require.NoError(t, artErr, ref)
		require.NoError(t, body.Close())
	}

	assert.Equal(t, []string{"/vi/LL/480x360.jpg", "/vi/nTR4o5Qy9dk/hqdefault.jpg"}, media.RequestPaths())
	require.Len(t, yt.Runs(t), 1, "only the mix needs yt-dlp")
}

// TestArtGoogleFails covers the art of a Google account's private playlist while the Data API fails. YouTube
// itself does not show the playlist, which is not remembered as one without art.
func TestArtGoogleFails(t *testing.T) {
	t.Parallel()

	media := youtubetest.NewMedia(t, pixel(t))
	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 1, Quota: true})
	tube := youtubetest.NewAPI(t, func(*youtubetest.Request) any {
		return youtubetest.AlertPage("ERROR", "The playlist does not exist.")
	})

	acct := googleAccount()

	src, err := connect(t.Context(), googleStore(t, &acct), &acct, ytdlptest.Missing(), splitClient(t, api, media),
		Endpoints{YouTube: tube.URL(), Google: "", LoopbackMedia: false})
	require.NoError(t, err)

	_, _, err = src.Art(t.Context(), googletest.PlaylistID(0))
	require.Error(t, err)
	require.NotErrorIs(t, err, source.ErrNoArt)

	api.Change(func(opts *googletest.Options) { opts.Quota = false })

	body, _, err := src.Art(t.Context(), googletest.PlaylistID(0))
	require.NoError(t, err)
	require.NoError(t, body.Close())
}

// TestPickThumb covers choosing a thumbnail. It takes the largest square one, else the largest,
// else the last, and none for no http link.
func TestPickThumb(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "https://b", pickThumb([]thumbnail{
		{URL: "https://a", Width: 1280, Height: 720},
		{URL: "https://b", Width: 544, Height: 544},
		{URL: "https://c", Width: 120, Height: 120},
	}))
	assert.Equal(t, "https://a", pickThumb([]thumbnail{{URL: "https://a", Width: 720, Height: 404}, {URL: "https://c"}}))
	assert.Equal(t, "https://c", pickThumb([]thumbnail{{URL: "https://a"}, {URL: "https://c"}}))
	assert.Empty(t, pickThumb([]thumbnail{{URL: "data:image/png;base64,AA"}}))
	assert.Empty(t, pickThumb(nil))
}

// TestThumbsBound covers the memory of thumbnails, which keeps the refs listed last alone. A ref listed
// again counts from then.
func TestThumbsBound(t *testing.T) {
	t.Parallel()

	memory := newThumbs()

	for i := range thumbLimit {
		memory.keep("ref"+strconv.Itoa(i), []thumbnail{{URL: "https://i.ytimg.com/" + strconv.Itoa(i)}})
	}

	memory.keep("ref0", []thumbnail{{URL: "https://i.ytimg.com/again"}})
	memory.keep("another", []thumbnail{{URL: "https://i.ytimg.com/another"}})

	assert.Empty(t, memory.get("ref1"), "the ref listed longest ago is dropped")
	assert.Equal(t, "https://i.ytimg.com/again", memory.get("ref0"))
	assert.Len(t, memory.urls, thumbLimit)

	memory.keep("", []thumbnail{{URL: "https://x"}})
	memory.keep("none", nil)
	assert.Empty(t, memory.get("none"))

	_, known := memory.lookup("none")
	assert.False(t, known, "a ref without a thumbnail is not remembered until a lookup misses")

	memory.miss("none")
	memory.miss("")

	target, known := memory.lookup("none")
	assert.True(t, known)
	assert.Empty(t, target)

	_, known = memory.lookup("")
	assert.False(t, known)
}

// get returns the thumbnail remembered for a ref.
//
// Parameters:
//   - ref: the video or playlist ID.
//
// Returns:
//   - string: the image URL, or "" when none is remembered.
func (t *thumbs) get(ref string) string {
	target, _ := t.lookup(ref)

	return target
}

// TestArtHosts covers the hosts a thumbnail comes from, YouTube's image hosts over https, such as
// i.ytimg.com for a video's thumbnail and lh3.googleusercontent.com for a song's cover. A thumbnail
// anywhere else, or over plain http, is refused before anything is sent.
func TestArtHosts(t *testing.T) {
	t.Parallel()

	server := youtubetest.NewMedia(t, pixel(t))
	src := newTestSource(t, ytdlptest.New(t), server)

	for ref, target := range map[string]string{
		"videoThumb0": "https://i.ytimg.com/vi/videoThumb0/hqdefault.jpg",
		"songCover00": "https://lh3.googleusercontent.com/cover=w544-h544",
	} {
		src.thumbs.keep(ref, []thumbnail{{URL: target}})

		image, _, err := src.Art(t.Context(), ref)
		require.NoError(t, err, target)
		require.NoError(t, image.Close())
	}

	for ref, refused := range map[string]struct {
		// target is the thumbnail's address.
		target string
		// want is the refusal, naming the address without its path and the host.
		want string
	}{
		"foreignHost": {
			target: "https://images.example/x.jpg",
			want:   `fetch thumbnail: Get "https://images.example": ` + offHost + ": images.example",
		},
		"lookalike00": {
			target: "https://i.ytimg.com.example/x.jpg",
			want:   `fetch thumbnail: Get "https://i.ytimg.com.example": ` + offHost + ": i.ytimg.com.example",
		},
		"plainHttp00": {
			target: "http://i.ytimg.com/vi/plainHttp00/hqdefault.jpg",
			want:   `fetch thumbnail: Get "http://i.ytimg.com": ` + offHost + ": i.ytimg.com",
		},
	} {
		src.thumbs.keep(ref, []thumbnail{{URL: refused.target}})

		_, _, err := src.Art(t.Context(), ref)
		require.EqualError(t, err, refused.want, refused.target)
	}
}
