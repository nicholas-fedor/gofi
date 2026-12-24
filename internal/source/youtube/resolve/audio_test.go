// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// TestDownloadInfo covers the info a download from the resolve reads. It holds the video's
// details with the format as its only one. The format's URL and headers are the ones gofi requests
// the media with, and no cookies are anywhere.
func TestDownloadInfo(t *testing.T) {
	t.Parallel()

	found := resolved{
		Video: json.RawMessage(`{"id":"dQw4w9WgXcQ","webpage_url":"https://www.youtube.com/watch?v=dQw4w9WgXcQ",` +
			`"is_live":true,"cookies":"SID=x"}`),
		Format: json.RawMessage(`{"format_id":"234","url":"https://manifest.googlevideo.com/hls",` +
			`"protocol":"m3u8_native","http_headers":{"Cookie":"SID=x","User-Agent":"yt"},"cookies":"SID=x"}`),
	}

	info := downloadInfo(&found, "https://manifest.googlevideo.com/other", http.Header{"User-Agent": {"yt"}})
	require.NotNil(t, info)
	assert.NotContains(t, string(info), "SID=x")

	var decoded map[string]any

	require.NoError(t, json.Unmarshal(info, &decoded))
	assert.Equal(t, "dQw4w9WgXcQ", decoded["id"])
	assert.Equal(t, true, decoded["is_live"])

	formats, ok := decoded["formats"].([]any)
	require.True(t, ok)
	require.Len(t, formats, 1)

	format, ok := formats[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "234", format["format_id"])
	assert.Equal(t, "m3u8_native", format["protocol"])
	assert.Equal(t, "https://manifest.googlevideo.com/other", format["url"])
	assert.Equal(t, map[string]any{"User-Agent": "yt"}, format["http_headers"])
}

// TestDownloadInfoNone covers a resolve that printed too little for a download from it. It printed
// no video, a video without an ID, no format, or output that is not an object.
func TestDownloadInfoNone(t *testing.T) {
	t.Parallel()

	format := json.RawMessage(`{"format_id":"251"}`)

	for name, found := range map[string]resolved{
		"no video":       {Video: nil, Format: format},
		"no id":          {Video: json.RawMessage(`{"title":"x"}`), Format: format},
		"no format":      {Video: json.RawMessage(`{"id":"dQw4w9WgXcQ"}`), Format: json.RawMessage(`{}`)},
		"not an object":  {Video: json.RawMessage(`"x"`), Format: format},
		"format is null": {Video: json.RawMessage(`{"id":"dQw4w9WgXcQ"}`), Format: json.RawMessage(`null`)},
	} {
		assert.Nil(t, downloadInfo(&found, "", http.Header{}), name)
	}
}

// TestResolve covers reading the chosen format, whose URL and headers stay in memory. Its size, its
// chunk size, and its length come from yt-dlp. It resolves through the video's watch page with the
// format asked for.
func TestResolve(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: "noise\n" + youtubetest.ResolveOutput(t, "webm", 1234)})
	resolver := newTestResolver(yt, false)

	found, err := resolver.resolvePlay(t.Context(), "dQw4w9WgXcQ", "")
	require.NoError(t, err)

	assert.Equal(t, "https://rr1---sn-fake.googlevideo.com/videoplayback?expire=1&sig=1", found.URL)
	assert.Equal(t, "Mozilla/5.0 (fake)", found.Header.Get("User-Agent"))
	assert.Equal(t, "251", found.FormatID)
	assert.Equal(t, int64(1234), found.Size)
	assert.Equal(t, int64(maxChunk), found.Chunk)
	assert.Equal(t, 45*time.Second, found.Duration)
	assert.True(t, found.Fetchable())
	assert.Equal(t, audio.CodecWebM, found.Codec())

	runs := yt.Runs(t)
	require.Len(t, runs, 1)
	assert.Equal(t, ytdlp.Args{}.Resolve("https://www.youtube.com/watch?v=dQw4w9WgXcQ", ""), runs[0])
}

// TestResolveUnsized covers a format whose size and extension yt-dlp does not give, and one that
// came with cookies and a Cookie header, which gofi still fetches itself, without the cookie.
func TestResolveUnsized(t *testing.T) {
	t.Parallel()

	format := youtubetest.ResolvedFormat("", 0)
	format["cookies"] = "SID=fake-session-cookie"
	format["http_headers"] = map[string]string{"User-Agent": "Mozilla/5.0 (fake)", "Cookie": "SID=fake"}

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveLine(t, format)})

	found, err := newTestResolver(yt, false).resolvePlay(t.Context(), "dQw4w9WgXcQ", "")
	require.NoError(t, err)

	assert.True(t, found.Fetchable())
	assert.Empty(t, found.Header.Get("Cookie"))
	assert.NotContains(t, string(found.Info), "SID=")
	assert.Equal(t, int64(-1), found.Size)
	assert.Equal(t, audio.CodecWebM, found.Codec())
}

// TestResolveAvailable covers the time that YouTube starts to serve a URL. It comes from yt-dlp, is
// past when yt-dlp gives none, and is 30 seconds after the resolve at most.
func TestResolveAvailable(t *testing.T) {
	t.Parallel()

	now := time.Now().Truncate(time.Second)

	for name, tt := range map[string]struct {
		at   any
		want time.Time
	}{
		"soon":     {at: now.Add(5 * time.Second).Unix(), want: now.Add(5 * time.Second)},
		"far away": {at: now.Add(time.Hour).Unix(), want: now.Add(30 * time.Second)},
		"none":     {at: nil, want: time.Unix(0, 0)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			chosen := youtubetest.ResolvedFormat("webm", 4096)
			chosen["available_at"] = tt.at

			yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveLine(t, chosen)})

			found, err := newTestResolver(yt, false).resolvePlay(t.Context(), testVideo, "")
			require.NoError(t, err)

			assert.WithinDuration(t, tt.want, found.Available, 5*time.Second)
			assert.NotContains(t, string(found.Info), "available_at", "yt-dlp's download does not wait as well")
		})
	}
}

// TestWaitAvailable covers the wait for a URL, which ends when YouTube serves it or when the caller
// stops. A time in the past needs no wait.
func TestWaitAvailable(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()

		past := &Audio{Available: start.Add(-time.Hour)}
		require.NoError(t, past.WaitAvailable(t.Context()))
		assert.Zero(t, time.Since(start))

		soon := &Audio{Available: start.Add(5 * time.Second)}

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		require.ErrorIs(t, soon.WaitAvailable(ctx), context.DeadlineExceeded)
		assert.Equal(t, time.Second, time.Since(start))

		require.NoError(t, soon.WaitAvailable(t.Context()))
		assert.Equal(t, 5*time.Second, time.Since(start))
	})
}

// TestResolveFails covers a ref that is no video ID, which runs nothing, output gofi cannot read,
// and a failed run.
func TestResolveFails(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "badoutput0x", Stdout: "{not json\n"},
		ytdlptest.Rule{Match: "", Exit: 1, Stderr: "ERROR: Private video\n"})
	resolver := newTestResolver(yt, false)

	_, err := resolver.resolvePlay(t.Context(), "-x", "")
	require.ErrorContains(t, err, "not a YouTube video or playlist ID")
	assert.Empty(t, yt.Runs(t))

	_, err = resolver.resolvePlay(t.Context(), "badoutput0x", "")
	require.ErrorIs(t, err, ytdlp.ErrBadOutput)

	_, err = resolver.resolvePlay(t.Context(), "dQw4w9WgXcQ", "")
	require.ErrorIs(t, err, refusal.ErrUnavailable)
}

// TestFetchable covers which formats gofi fetches itself. Those are plain HTTP and HTTPS files at
// https addresses on YouTube's media hosts, and none elsewhere.
func TestFetchable(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{
		"https://rr1---sn-fake.googlevideo.com/videoplayback", "https://www.youtube.com/a", "https://youtube.com/a",
	} {
		file := Audio{URL: raw, protocol: "https", trusts: trustsMedia}
		assert.True(t, file.Fetchable(), raw)
	}

	for _, other := range []Audio{
		{URL: "https://rr1.googlevideo.com/v", protocol: "m3u8_native", trusts: trustsMedia},
		{URL: "", protocol: "https", trusts: trustsMedia},
		{URL: "http://rr1.googlevideo.com/v", protocol: "http", trusts: trustsMedia},
		{URL: "https://evilgooglevideo.com/v", protocol: "https", trusts: trustsMedia},
		{URL: "https://googlevideo.com.example/v", protocol: "https", trusts: trustsMedia},
		{URL: "https://user@rr1.googlevideo.com/v", protocol: "https", trusts: trustsMedia},
		{URL: "https://127.0.0.1/v", protocol: "https", trusts: trustsMedia},
	} {
		assert.False(t, other.Fetchable(), "%+v", other)
	}
}

// TestRequest covers a request for a range of the media, which repeats the headers that go with the URL
// and leaves the format's own unchanged. The failure for a URL that does not parse keeps the signature
// out.
func TestRequest(t *testing.T) {
	t.Parallel()

	file := Audio{URL: "https://rr1.googlevideo.com/v?sig=s3cret", Header: http.Header{"User-Agent": {"test"}}}

	req, err := file.Request(t.Context(), 5, 9)
	require.NoError(t, err)
	assert.Equal(t, http.MethodGet, req.Method)
	assert.Equal(t, file.URL, req.URL.String())
	assert.Equal(t, http.Header{"User-Agent": {"test"}, "Range": {"bytes=5-9"}}, req.Header)
	assert.Equal(t, http.Header{"User-Agent": {"test"}}, file.Header)

	bad := Audio{URL: "https://rr1.googlevideo.com/%zz?sig=s3cret"}

	_, err = bad.Request(t.Context(), 0, 1)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "s3cret")
}
