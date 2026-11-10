// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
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
	"github.com/nicholas-fedor/gofi/internal/stream/seek"
)

// fixtureFile serves a fixture's byte ranges from memory, as a server that sends ranges does.
type fixtureFile []byte

// testLength is how long the 45-second fixtures last.
const testLength = 45 * time.Second

// openAt opens a fixture partway through, as the fake resolves it and the server serves it.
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

// planned returns where [seek.Find] opens a fixture at offset, and what a stream opened there
// holds: the plan's splice of the file from its first byte.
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

// TestOpenAtWebM covers starting a WebM file partway through, after a single request for the
// head. The stream is the header, with the Segment's size marked unknown. Then comes the file
// from the Cluster of the last cue point at or before the offset, which Start names.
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

// TestOpenAtFallsBack covers a head YouTube refuses, with no account and with cookies. The
// stream is yt-dlp's download from the info the resolve printed. It plays from the start and
// keeps the format.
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
			assert.Equal(t, "251", runs[1][slices.Index(runs[1], "--format")+1])
			assert.Equal(t, cookies, slices.Contains(runs[1], "--cookies-from-browser"))
			assertInfo(t, yt.Input(t))
		})
	}
}

// TestOpenAtRefusedCut covers a head YouTube serves and a cut it then refuses, as it now and then
// does. It runs with no account and with cookies. The stream falls back to yt-dlp's download
// from the start, as [Source.Open] does.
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

// TestOpenAtDecodes covers what the splice is for. ffmpeg decodes the stream through stdin from
// the cue point to the end of the file, as the registry decodes it.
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
