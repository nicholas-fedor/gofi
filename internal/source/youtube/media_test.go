// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"io"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// TestResolve covers reading the chosen format. Its URL and headers stay in memory. Its size,
// its chunk size and its length come from yt-dlp. It resolves through the video's watch page
// with the format asked for.
func TestResolve(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: "noise\n" + resolveOutput(t, "webm", 1234)})
	src := newTestSource(t, yt, nil)

	found, err := src.resolvePlay(t.Context(), "dQw4w9WgXcQ", audioFormat)
	require.NoError(t, err)

	assert.Equal(t, "https://rr1---sn-fake.googlevideo.com/videoplayback?expire=1&sig=1", found.url)
	assert.Equal(t, "Mozilla/5.0 (fake)", found.header.Get("User-Agent"))
	assert.Equal(t, "251", found.formatID)
	assert.Equal(t, int64(1234), found.size)
	assert.Equal(t, int64(maxChunk), found.chunk)
	assert.Equal(t, 45*time.Second, found.duration)
	assert.True(t, found.fetchable())
	assert.Equal(t, audio.CodecWebM, found.codec())

	runs := yt.Runs(t)
	require.Len(t, runs, 1)
	assert.Equal(t, audioFormat, runs[0][slices.Index(runs[0], "--format")+1])
	assert.Equal(t, "https://www.youtube.com/watch?v=dQw4w9WgXcQ", runs[0][len(runs[0])-1])
}

// TestResolveUnsized covers a format whose size and extension yt-dlp does not give, and one that
// came with cookies and a Cookie header, which gofi still fetches itself, without the cookie.
func TestResolveUnsized(t *testing.T) {
	t.Parallel()

	format := resolvedFormat("", 0)
	format["cookies"] = "SID=fake-session-cookie"
	format["http_headers"] = map[string]string{"User-Agent": "Mozilla/5.0 (fake)", "Cookie": "SID=fake"}

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: resolveLine(t, format)})

	found, err := newTestSource(t, yt, nil).resolvePlay(t.Context(), "dQw4w9WgXcQ", audioFormat)
	require.NoError(t, err)

	assert.True(t, found.fetchable())
	assert.Empty(t, found.header.Get("Cookie"))
	assert.NotContains(t, string(found.info), "SID=")
	assert.Equal(t, int64(-1), found.size)
	assert.Equal(t, audio.CodecWebM, found.codec())
}

// TestResolveFails covers a ref that is no video ID, which runs nothing, output gofi cannot
// read, and a failed run.
func TestResolveFails(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "badoutput0x", Stdout: "{not json\n"},
		ytdlptest.Rule{Match: "", Exit: 1, Stderr: "ERROR: Private video\n"})
	src := newTestSource(t, yt, nil)

	_, err := src.resolvePlay(t.Context(), "-x", audioFormat)
	require.ErrorIs(t, err, links.ErrBadRef)
	assert.Empty(t, yt.Runs(t))

	_, err = src.resolvePlay(t.Context(), "badoutput0x", audioFormat)
	require.ErrorIs(t, err, ErrBadOutput)

	_, err = src.resolvePlay(t.Context(), "dQw4w9WgXcQ", audioFormat)
	require.ErrorIs(t, err, ytdlp.ErrUnavailable)
}

// TestFetchable covers which formats gofi fetches itself: plain HTTP and HTTPS files at https
// addresses on YouTube's media hosts, and none elsewhere.
func TestFetchable(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{
		"https://rr1---sn-fake.googlevideo.com/videoplayback", "https://www.youtube.com/a", "https://youtube.com/a",
	} {
		file := resolvedAudio{url: raw, protocol: "https"}
		assert.True(t, file.fetchable(), raw)
	}

	for _, other := range []resolvedAudio{
		{url: "https://rr1.googlevideo.com/v", protocol: "m3u8_native"},
		{url: "", protocol: "https"},
		{url: "http://rr1.googlevideo.com/v", protocol: "http"},
		{url: "https://evilgooglevideo.com/v", protocol: "https"},
		{url: "https://googlevideo.com.example/v", protocol: "https"},
		{url: "https://user@rr1.googlevideo.com/v", protocol: "https"},
		{url: "https://127.0.0.1/v", protocol: "https"},
	} {
		assert.False(t, other.fetchable(), "%+v", other)
	}
}

// TestGetRange covers a range request. The format's headers and the Range header go with it, and
// a partial answer passes. A refusal is a StatusError, which 403 and 410 mark as expired.
func TestGetRange(t *testing.T) {
	t.Parallel()

	server := youtubetest.NewMedia(t, []byte("0123456789"))
	server.Refuse("old", http.StatusForbidden)
	server.Refuse("gone", http.StatusGone)
	server.Refuse("busy", http.StatusTooManyRequests)

	src := newTestSource(t, ytdlptest.New(t), server)
	file := &resolvedAudio{url: "https://rr1---sn-fake.googlevideo.com/videoplayback?sig=ok", header: http.Header{}}

	resp, err := src.getRange(t.Context(), file, 2, 4)
	require.NoError(t, err)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, "234", string(body))

	ranges, _ := server.Requests()
	assert.Equal(t, []string{"bytes=2-4"}, ranges)

	for sig, isExpired := range map[string]bool{"old": true, "gone": true, "busy": false} {
		file.url = "https://rr1---sn-fake.googlevideo.com/videoplayback?sig=" + sig

		_, err = src.getRange(t.Context(), file, 0, 4) //nolint:bodyclose // A refusal has no body to close.
		require.ErrorIs(t, err, ErrRefused)
		assert.Equal(t, isExpired, expired(err), sig)
		assert.NotContains(t, err.Error(), "sig=")
	}
}

// TestLastLine covers taking the last line yt-dlp printed.
func TestLastLine(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "{}", string(lastLine([]byte("noise\n{}\n\n"))))
	assert.Empty(t, string(lastLine(nil)))
}
