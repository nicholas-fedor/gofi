// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ranged"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
	"github.com/nicholas-fedor/gofi/internal/stream/seek"
)

// fixtureFile serves a fixture's byte ranges from memory.
type fixtureFile []byte

// testLength is how long the 45-second fixtures last.
const testLength = 45 * time.Second

// Fetch answers a range request for the fixture with HTTP 206.
//
// Parameters:
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: nil.
func (f fixtureFile) Fetch(_ context.Context, first, last int64) (*http.Response, error) {
	if last < 0 || last >= int64(len(f)) {
		last = int64(len(f)) - 1
	}

	header := http.Header{"Content-Range": {fmt.Sprintf("bytes %d-%d/%d", first, last, len(f))}}

	return &http.Response{
		StatusCode: http.StatusPartialContent, Header: header, ContentLength: last - first + 1,
		Body: io.NopCloser(bytes.NewReader(f[first : last+1])),
	}, nil
}

// fallbackSource returns the source a fallback test plays through, which has no account or reads
// the browser's cookies.
//
// Parameters:
//   - t: the test.
//   - cookies: whether the source reads cookies.
//   - yt: the fake yt-dlp.
//   - server: the media server.
//
// Returns:
//   - *service: the source.
func fallbackSource(t *testing.T, cookies bool, yt *ytdlptest.Fake, server *youtubetest.Media) *service {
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

// TestOpenWithCookies covers a source with browser cookies playing as one without does.
//
// gofi fetches the signed media URL itself in ranges, without a cookie. Playing and seeking then
// each run yt-dlp once, for the resolve, and never for a download. The resolve reads no cookies for
// a video that plays without them.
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

// TestOpenBackupHost covers a video whose assigned media host has no address in DNS.
//
// It plays from the backup host that its URL names. gofi fetches it itself in ranges, and yt-dlp
// runs only for the resolve.
func TestOpenBackupHost(t *testing.T) {
	t.Parallel()

	const missing, backup = "rr1---sn-near.googlevideo.com", "rr3---sn-far.googlevideo.com"

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)

	format := youtubetest.ResolvedFormat("webm", len(data))
	format["url"] = "https://" + missing + "/videoplayback?expire=1&mn=sn-near,sn-far&fvip=3&sig=1"

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveLine(t, format)})

	lookup := func(_ context.Context, host string) ([]string, error) {
		if strings.TrimSuffix(host, ".") != backup {
			return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
		}

		return []string{"192.0.2.1"}, nil
	}

	// The client connects to a host only when DNS has it, as the real one does.
	reached := testClient(t, server)
	client := &http.Client{Transport: httpxtest.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
		_, err := lookup(req.Context(), req.URL.Hostname())
		if err != nil {
			return nil, err
		}

		return reached.Transport.RoundTrip(req)
	})}

	src := newTestSource(t, yt, server)
	src.resolver = resolve.New(&resolve.Config{
		Tube: src.tube, Runner: yt.Runner(), Client: client, Cookies: nil, Trusts: Endpoints{}.trusts, Lookup: lookup,
	})
	src.media = ranged.NewClient(client, src.resolver, src.idle)

	stream, err := src.Open(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)
	readAll(t, stream.Body, data)

	assert.Len(t, yt.Runs(t), 1, "yt-dlp resolves the video and downloads nothing")
}

// TestOpenEarly covers a new URL that YouTube refuses at first and serves half a second later. gofi
// fetches it itself, and yt-dlp runs only for the resolve.
func TestOpenEarly(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	server.Refuse("1", http.StatusForbidden)

	format := youtubetest.ResolvedFormat("webm", len(data))
	format["available_at"] = time.Now().Add(20 * time.Second).Unix()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveLine(t, format)})
	reached := testClient(t, server)

	client := &http.Client{Transport: httpxtest.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
		// The first request alone is refused.
		defer server.Refuse("1", 0)

		return reached.Transport.RoundTrip(req)
	})}

	src := newTestSource(t, yt, server)
	src.media = ranged.NewClient(client, src.resolver, src.idle)

	stream, err := src.Open(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)
	readAll(t, stream.Body, data)

	assert.Len(t, yt.Runs(t), 1, "yt-dlp resolves the video and downloads nothing")
}

// TestOpenFallsBack covers a first range YouTube refuses.
//
// With no account and with cookies, yt-dlp downloads the audio from the info the resolve printed.
// It reads the info on its input, so it does not extract the video again.
//
// The download keeps to the resolved format and reads the browser's cookies when the source has
// them, and its arguments have no link and no media URL. A cookie is in neither its arguments nor
// its input.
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
			assert.Contains(t, pipe[slices.Index(pipe, "--format")+1], "251/", "the download keeps to the format")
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

// TestOpenLiveStream covers media gofi does not fetch itself, such as a live stream's HLS playlist.
// gofi makes no media request, and yt-dlp downloads from the info. The info leaves out the cookies
// yt-dlp keeps with a format and any Cookie header it gave.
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

// assertInfo checks the info a download read on its input.
//
// The info has the video with its watch page. yt-dlp extracts the video again from that page when
// the download from the info fails. Its only format is the resolved one, with its media URL and
// without a cookie.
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

// TestOpenPipeWaits covers a download for a URL that YouTube does not serve yet. yt-dlp does not
// start before then, which keeps the wait out of the stall limit.
func TestOpenPipeWaits(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "", Stdout: "audio"})
	file := &resolve.Audio{FormatID: "251", Info: []byte(`{"id":"dQw4w9WgXcQ"}`), Available: time.Now().Add(time.Minute)}

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	_, err := newTestSource(t, yt, nil).openPipe(ctx, "dQw4w9WgXcQ", file)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Empty(t, yt.Runs(t))
}

// TestOpenPipeStalls covers a download through yt-dlp that stops sending. The read ends with the
// stall once the stream has sent nothing for its idle limit, where it would otherwise wait on
// yt-dlp without end.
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
		require.EqualError(t, readErr, "the stream stopped sending")
	case <-time.After(10 * time.Second):
		t.Fatal("the read waited on a download that sends nothing")
	}
}

// openAt opens a fixture partway through.
//
// Parameters:
//   - t: the test.
//   - name: the fixture.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the stream, closed when the test ends.
//   - []byte: the fixture.
//   - *youtubetest.Media: the server.
func openAt(t *testing.T, name string, offset time.Duration) (*audio.Stream, []byte, *youtubetest.Media) {
	t.Helper()

	data := audioFixture(t, name)
	server := youtubetest.NewMedia(t, data)
	ext := strings.TrimPrefix(filepath.Ext(name), ".")
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveOutput(t, ext, len(data))})

	stream, err := newTestSource(t, yt, server).OpenAt(t.Context(), "dQw4w9WgXcQ", offset)
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	return stream, data, server
}

// planned returns where [seek.Find] opens a fixture at offset, and what a stream opened there
// holds, the plan's splice of the file from its first byte.
//
// Parameters:
//   - t: the test.
//   - data: the fixture.
//   - offset: where to start.
//
// Returns:
//   - *seek.Plan: the plan.
//   - []byte: the stream's bytes.
func planned(t *testing.T, data []byte, offset time.Duration) (*seek.Plan, []byte) {
	t.Helper()

	cut, err := seek.Find(t.Context(), fixtureFile(data), offset)
	require.NoError(t, err)

	shaped, err := cut.Splice(bytes.NewReader(data[cut.First:]))
	require.NoError(t, err)

	want, err := io.ReadAll(shaped)
	require.NoError(t, err)

	return cut, want
}

// TestOpenAtWebM covers starting a WebM file partway through, after one request for the head. The
// stream is the header, with the Segment's size marked unknown. Then comes the file from the
// Cluster of the last cue point at or before the offset, which Start names.
func TestOpenAtWebM(t *testing.T) {
	t.Parallel()

	stream, data, server := openAt(t, "dash.webm", 22*time.Second)
	cut, want := planned(t, data, 22*time.Second)

	require.Positive(t, cut.First)
	assert.Equal(t, cut.Start, stream.Start)
	assert.Equal(t, testLength, stream.Length)
	assert.Equal(t, audio.CodecWebM, stream.Codec)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(want, got), "the header, then the file from the cue")

	ranges, _ := server.Requests()
	assert.Equal(t, "bytes=0-65535", ranges[0])
	assert.Contains(t, ranges[1], "bytes="+strconv.FormatInt(cut.First, 10)+"-")

	_, ok := stream.Body.(interface {
		Prime(ctx context.Context, n int) error
	})
	assert.True(t, ok, "the registry primes the read-ahead")
}

// TestOpenAtM4A covers starting a fragmented MP4 file partway through. The header ends with the
// moov box, and the file goes on from the fragment the sidx lists at or before the offset.
func TestOpenAtM4A(t *testing.T) {
	t.Parallel()

	stream, data, _ := openAt(t, "dash.m4a", 30*time.Second)
	cut, want := planned(t, data, 30*time.Second)

	assert.Positive(t, stream.Start)
	assert.LessOrEqual(t, stream.Start, 30*time.Second)
	assert.Equal(t, cut.Start, stream.Start)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(want, got), "the header, then the file from the fragment")
	assert.Equal(t, "moof", string(data[cut.First+4:cut.First+8]), "a fragment starts the cut")
}

// TestOpenAtCuesLast covers a WebM file whose Cues lie after its Clusters, which are read from
// where its SeekHead says. This file is small enough for its head to hold them.
func TestOpenAtCuesLast(t *testing.T) {
	t.Parallel()

	stream, _, server := openAt(t, "cues-end.webm", 12*time.Second)

	assert.Positive(t, stream.Start)
	assert.LessOrEqual(t, stream.Start, 12*time.Second)

	ranges, _ := server.Requests()
	assert.Len(t, ranges, 2, "the head, which holds the Cues, then the stream")
}

// TestOpenAtNoIndex covers a file gofi finds no index in, which streams from its start, and an
// offset before the first cue point.
func TestOpenAtNoIndex(t *testing.T) {
	t.Parallel()

	data := bytes.Repeat([]byte("not an indexed format "), 100)
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveOutput(t, "mp4", len(data))})

	stream, err := newTestSource(t, yt, server).OpenAt(t.Context(), "dQw4w9WgXcQ", 10*time.Second)
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	assert.Zero(t, stream.Start)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data, got))
}

// TestOpenAtFallsBack covers a head YouTube refuses, with no account and with cookies. The stream
// is yt-dlp's download from the info the resolve printed, which plays from the start and keeps the
// format.
func TestOpenAtFallsBack(t *testing.T) {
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

			stream, err := fallbackSource(t, cookies, yt, server).OpenAt(t.Context(), "dQw4w9WgXcQ", 20*time.Second)
			require.NoError(t, err)

			assert.Zero(t, stream.Start)
			readAll(t, stream.Body, data)

			runs := yt.Runs(t)
			require.Len(t, runs, 2, "the resolve, then the download")
			assert.Contains(t, runs[1][slices.Index(runs[1], "--format")+1], "251/", "the download keeps to the format")
			assert.Equal(t, cookies, slices.Contains(runs[1], "--cookies-from-browser"))
			assertInfo(t, yt.Input(t))
		})
	}
}

// TestOpenAtRefusedCut covers a head YouTube serves and a cut it then refuses, with no account and
// with cookies. The stream falls back to yt-dlp's download from the start.
func TestOpenAtRefusedCut(t *testing.T) {
	t.Parallel()

	for name, cookies := range map[string]bool{"no account": false, "cookies": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			data := audioFixture(t, "dash.webm")
			server := youtubetest.NewMedia(t, data)
			server.RefuseAfter(1, http.StatusForbidden)

			yt := ytdlptest.New(t,
				ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveOutput(t, "webm", len(data))},
				ytdlptest.Rule{Match: "--load-info-json -", Cat: audioFixturePath(t, "dash.webm")},
			)

			stream, err := fallbackSource(t, cookies, yt, server).OpenAt(t.Context(), "dQw4w9WgXcQ", 20*time.Second)
			require.NoError(t, err)

			assert.Zero(t, stream.Start)
			readAll(t, stream.Body, data)

			ranges, _ := server.Requests()
			assert.Len(t, ranges, 2, "the head was served and the cut refused")

			for _, header := range server.CookieHeaders() {
				assert.Empty(t, header, "gofi sends no cookie")
			}

			runs := yt.Runs(t)
			require.Len(t, runs, 2, "the resolve, then the download")
			assert.Equal(t, cookies, slices.Contains(runs[1], "--cookies-from-browser"))
		})
	}
}

// TestOpenAtDecodes covers what the splice is for. ffmpeg decodes the stream through stdin from the
// cue point to the end of the file.
func TestOpenAtDecodes(t *testing.T) {
	t.Parallel()

	ff, err := ffmpeg.Find(t.Context(), output.DefaultSampleRate)
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	for _, name := range []string{"dash.webm", "dash.m4a"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			stream, _, _ := openAt(t, name, 20*time.Second)

			dec, err := ff.Decode(t.Context(), decode.Input{Body: stream.Body, Path: "", Codec: audio.CodecUnknown, Rate: 0})
			require.NoError(t, err)

			t.Cleanup(func() { _ = dec.Stream.Close() })

			frames, buf := 0, make([][2]float64, 4096)
			for {
				n, ok := dec.Stream.Stream(buf)
				frames += n

				if !ok {
					break
				}
			}

			require.NoError(t, dec.Stream.Err())

			decoded, _ := audio.FrameTime(int64(frames), int(dec.Format.SampleRate))
			assert.InDelta(t, (testLength - stream.Start).Seconds(), decoded.Seconds(), 0.5)
		})
	}
}

// drain reads a stream to its end and closes it.
//
// Parameters:
//   - t: the test.
//   - body: the stream's body.
func drain(t *testing.T, body io.ReadCloser) {
	t.Helper()

	_, err := io.Copy(io.Discard, body)
	require.NoError(t, err)
	require.NoError(t, body.Close())
}

// TestOpenUsesCache covers an open, an open again, and a seek of the same video running yt-dlp
// once.
func TestOpenUsesCache(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.FreshOutput(t, len(data), time.Now())})
	src := newTestSource(t, yt, server)

	for range 2 {
		stream, err := src.Open(t.Context(), "dQw4w9WgXcQ")
		require.NoError(t, err)
		drain(t, stream.Body)
	}

	sought, err := src.OpenAt(t.Context(), "dQw4w9WgXcQ", 20*time.Second)
	require.NoError(t, err)
	assert.Positive(t, sought.Start)
	require.NoError(t, sought.Body.Close())
	assert.Len(t, yt.Runs(t), 1, "the seek and the second open take the cached format")
}

// TestOpenRefusedCache covers a cached URL YouTube now refuses. The open drops it, resolves once
// more, and plays the fresh URL without yt-dlp's download.
func TestOpenRefusedCache(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.FreshOutput(t, len(data), time.Now())})
	src := newTestSource(t, yt, server)

	stream, err := src.Open(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)
	drain(t, stream.Body)

	server.Refuse("1", http.StatusForbidden)

	stream, err = src.Open(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)
	readAll(t, stream.Body, data)

	runs := yt.Runs(t)
	require.Len(t, runs, 2, "the refused URL resolves once more")

	for _, run := range runs {
		assert.NotContains(t, run, "--output", "no run downloads")
	}

	_, sigs := server.Requests()
	assert.Equal(t, "2", sigs[len(sigs)-1], "the fresh URL plays")
}

// TestEndpointsTrusts covers the addresses from which gofi itself fetches media. It trusts https on
// YouTube's media hosts, and plain http from the loopback address only when the source allows it.
func TestEndpointsTrusts(t *testing.T) {
	t.Parallel()

	// tests lists addresses of media with whether gofi fetches them, without and with loopback.
	tests := []struct {
		raw      string
		strict   bool
		loopback bool
	}{
		{raw: "https://rr1---sn-fake.googlevideo.com/video", strict: true, loopback: true},
		{raw: "https://www.youtube.com/a", strict: true, loopback: true},
		{raw: "http://rr1.googlevideo.com/video", strict: false, loopback: false},
		{raw: "http://127.0.0.1:4321/media.webm", strict: false, loopback: true},
		{raw: "http://192.168.1.2/media.webm", strict: false, loopback: false},
		{raw: "https://youtube.com.example/a", strict: false, loopback: false},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Parallel()

			target, err := url.Parse(tt.raw)
			require.NoError(t, err)
			assert.Equal(t, tt.strict, Endpoints{}.trusts(target), "without loopback")
			assert.Equal(t, tt.loopback, Endpoints{YouTube: "", Google: "", LoopbackMedia: true}.trusts(target), "with loopback")
		})
	}
}
