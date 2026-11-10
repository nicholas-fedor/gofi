// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"
)

// fallbackSource returns the source a fallback test plays through: one with no account, or one
// that reads the browser's cookies.
//
// Parameters:
//   - t: the test.
//   - cookies: whether the source reads cookies.
//   - yt: the fake yt-dlp.
//   - server: the media server.
//
// Returns:
//   - *Source: the source.
func fallbackSource(t *testing.T, cookies bool, yt *ytdlptest.Fake, server *youtubetest.Media) *Source {
	t.Helper()

	if cookies {
		return newCookieSource(t, yt, server)
	}

	return newTestSource(t, yt, server)
}

// readAll reads a stream to its end and checks it holds data.
//
// Parameters:
//   - t: the test.
//   - body: the stream, closed when the test ends.
//   - data: what it must hold.
func readAll(t *testing.T, body io.ReadCloser, data []byte) {
	t.Helper()

	t.Cleanup(func() { _ = body.Close() })

	got, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data, got))
}

// TestOpenWithCookies covers a source with browser cookies playing as one without does. gofi
// fetches the signed media URL itself in ranges, without a cookie. So playing and seeking each
// run yt-dlp once, for the resolve, and never for a download. The resolve reads no cookies for a
// video that plays without them.
func TestOpenWithCookies(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveOutput(t, "webm", len(data))})
	src := newCookieSource(t, yt, server)

	stream, err := src.Open(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)
	readAll(t, stream.Body, data)

	sought, err := src.OpenAt(t.Context(), "dQw4w9WgXcQ", 20*time.Second)
	require.NoError(t, err)
	assert.Positive(t, sought.Start, "the seek starts at a cue point, not the file's start")
	require.NoError(t, sought.Body.Close())

	runs := yt.Runs(t)
	require.Len(t, runs, 2, "one resolve for each open")

	for _, run := range runs {
		assert.NotContains(t, run, "--cookies-from-browser", "a video that plays without cookies resolves without them")
		assert.NotContains(t, run, "--output", "no run downloads")
	}

	for _, header := range server.CookieHeaders() {
		assert.Empty(t, header, "gofi sends no cookie")
	}
}

// TestOpenFallsBack covers a first range YouTube refuses, as it might a URL that needs cookies.
// With no account and with cookies, yt-dlp downloads the audio from the info the resolve printed.
// It reads the info on its input, so it does not extract the video again. The download keeps to
// the resolved format and reads the browser's cookies when the source has them. It names no
// link. Neither its arguments nor its input carry a cookie, and its arguments carry no media URL.
func TestOpenFallsBack(t *testing.T) {
	t.Parallel()

	for name, cookies := range map[string]bool{"no account": false, "cookies": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			data := audioFixture(t, "dash.webm")
			server := youtubetest.NewMedia(t, data)
			server.Refuse("1", http.StatusForbidden)

			yt := ytdlptest.New(t,
				ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveOutput(t, "webm", len(data))},
				ytdlptest.Rule{Match: "--load-info-json -", Cat: audioFixturePath(t, "dash.webm")},
			)

			stream, err := fallbackSource(t, cookies, yt, server).Open(t.Context(), "dQw4w9WgXcQ")
			require.NoError(t, err)
			readAll(t, stream.Body, data)

			runs := yt.Runs(t)
			require.Len(t, runs, 2, "the resolve, then the download")

			pipe := runs[1]
			assert.Equal(t, "251", pipe[slices.Index(pipe, "--format")+1])
			assert.Equal(t, []string{"--output", "-", "--load-info-json", "-"}, pipe[len(pipe)-4:])
			assert.NotContains(t, pipe, "--", "the download names no link")
			assert.Equal(t, cookies, slices.Contains(pipe, "--cookies-from-browser"))

			for _, run := range runs {
				assert.NotContains(t, strings.Join(run, " "), "googlevideo", "argv never carries the media URL")
			}

			assertInfo(t, yt.Input(t))
		})
	}
}

// TestOpenLiveStream covers media gofi does not fetch itself, such as a live stream's HLS
// playlist. No media request is made, and yt-dlp downloads from the info. The info leaves out
// the cookies yt-dlp keeps with a format and any Cookie header it gave.
func TestOpenLiveStream(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)

	format := youtubetest.ResolvedFormat("mp4", 0)
	format["protocol"], format["cookies"] = "m3u8_native", "SID=fake-session-cookie"
	format["http_headers"] = map[string]string{"User-Agent": "Mozilla/5.0 (fake)", "Cookie": "SID=fake-session-cookie"}

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveLine(t, format)},
		ytdlptest.Rule{Match: "--load-info-json -", Cat: audioFixturePath(t, "dash.webm")},
	)

	stream, err := newCookieSource(t, yt, server).Open(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)
	readAll(t, stream.Body, data)

	paths := server.RequestPaths()
	assert.Empty(t, paths, "gofi requests no media it does not fetch itself")

	input := yt.Input(t)
	assert.NotContains(t, input, "fake-session-cookie", "no cookie passes back to yt-dlp")
	assertInfo(t, input)
}

// TestOpenPipeWithoutInfo covers a resolve that printed no video ID, so no info can be built.
// yt-dlp downloads the audio from the video's watch page instead and reads nothing on its input.
func TestOpenPipeWithoutInfo(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	format := youtubetest.ResolvedFormat("webm", len(data))
	format["protocol"] = "m3u8_native"

	line, err := json.Marshal(map[string]any{"video": map[string]any{}, "format": format})
	require.NoError(t, err)

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "--print", Stdout: string(line) + "\n"},
		ytdlptest.Rule{Match: "--output - --", Cat: audioFixturePath(t, "dash.webm")},
	)

	stream, err := newTestSource(t, yt, nil).Open(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)
	readAll(t, stream.Body, data)

	runs := yt.Runs(t)
	require.Len(t, runs, 2)
	assert.Equal(t, []string{"--", "https://www.youtube.com/watch?v=dQw4w9WgXcQ"}, runs[1][len(runs[1])-2:])
	assert.NotContains(t, runs[1], "--load-info-json")
	assert.Empty(t, yt.Input(t))
}

// assertInfo checks the info a download read on its input. The info holds the video with its
// watch page, which yt-dlp extracts again from when the download from the info fails. Its only
// format is the resolved one, with its media URL and without a cookie.
//
// Parameters:
//   - t: the test.
//   - input: what the download read.
func assertInfo(t *testing.T, input string) {
	t.Helper()

	var info struct {
		ID      string           `json:"id"`
		Page    string           `json:"webpage_url"` //nolint:tagliatelle // yt-dlp's info dictionary.
		Formats []map[string]any `json:"formats"`
	}

	require.NoError(t, json.Unmarshal([]byte(input), &info), "the download read the info: %q", input)
	assert.Equal(t, "dQw4w9WgXcQ", info.ID)
	assert.Equal(t, "https://www.youtube.com/watch?v=dQw4w9WgXcQ", info.Page)
	require.Len(t, info.Formats, 1)
	assert.Equal(t, "251", info.Formats[0]["format_id"])
	assert.Contains(t, info.Formats[0]["url"], "googlevideo.com")
	assert.NotContains(t, info.Formats[0], "cookies")

	headers, ok := info.Formats[0]["http_headers"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "Mozilla/5.0 (fake)", headers["User-Agent"])
	assert.NotContains(t, headers, "Cookie")
}

// TestOpenPipeStalls covers a download through yt-dlp that stops sending, as one does whose
// server keeps the connection open and sends nothing. The read ends with
// [readahead.ErrStalled] once the stream sent nothing for its idle limit, rather than waiting
// on yt-dlp for good.
func TestOpenPipeStalls(t *testing.T) {
	t.Parallel()

	format := youtubetest.ResolvedFormat("webm", 4096)
	format["protocol"] = "m3u8_native"

	line, err := json.Marshal(map[string]any{"video": map[string]any{}, "format": format})
	require.NoError(t, err)

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "--print", Stdout: string(line) + "\n"},
		ytdlptest.Rule{Match: "--output - --", Sleep: "1m", Stdout: "late"},
	)

	src := newTestSource(t, yt, nil)
	src.idle = 200 * time.Millisecond

	stream, err := src.Open(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	read := make(chan error, 1)

	go func() {
		_, readErr := io.ReadAll(stream.Body)
		read <- readErr
	}()

	select {
	case readErr := <-read:
		require.ErrorIs(t, readErr, readahead.ErrStalled)
	case <-time.After(10 * time.Second):
		t.Fatal("the read waited on a download that sends nothing")
	}
}
