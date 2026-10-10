// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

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
//   - *sources.Stream: the stream, closed when the test ends.
//   - []byte: the fixture.
//   - *mediaServer: the server.
func openAt(t *testing.T, name string, offset time.Duration) (*sources.Stream, []byte, *mediaServer) {
	t.Helper()

	data := fixture(t, name)
	server := newMediaServer(t, data)
	ext := strings.TrimPrefix(filepath.Ext(name), ".")
	yt := newFake(t, fakeRule{Match: "--print", Stdout: resolveOutput(t, ext, len(data), false)})

	stream, err := newTestSource(t, yt, server).OpenAt(t.Context(), "dQw4w9WgXcQ", offset)
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	return stream, data, server
}

// TestOpenAtWebM covers starting a WebM file partway through: the stream is the header, with
// the Segment's size marked unknown, then the file from the Cluster of the last cue point at or
// before the offset, which Start names, after a single request for the head.
func TestOpenAtWebM(t *testing.T) {
	t.Parallel()

	stream, data, server := openAt(t, "dash.webm", 22*time.Second)

	index, ok := parseWebM(data[:headBytes])
	require.True(t, ok)

	want := cut{header: nil, pos: 0, start: 0}
	for _, cue := range index.cues {
		if cue.at <= 22*time.Second {
			want = cut{header: index.header(data), pos: cue.pos, start: cue.at}
		}
	}

	require.Positive(t, want.pos)
	assert.Equal(t, want.start, stream.Start)
	assert.Equal(t, testLength, stream.Length)
	assert.Equal(t, "youtube.webm", stream.Name)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(append(want.header, data[want.pos:]...), got), "the header, then the file from the cue")

	ranges, _ := server.requests()
	assert.Equal(t, "bytes=0-65535", ranges[0])
	assert.Contains(t, ranges[1], "bytes="+strconv.FormatInt(want.pos, 10)+"-")

	_, ok = stream.Body.(interface {
		Prime(ctx context.Context, n int) error
	})
	assert.True(t, ok, "the registry primes the read-ahead")
}

// TestOpenAtM4A covers starting a fragmented MP4 file partway through: the header ends with the
// moov box, and the file goes on from the fragment the sidx lists at or before the offset.
func TestOpenAtM4A(t *testing.T) {
	t.Parallel()

	stream, data, _ := openAt(t, "dash.m4a", 30*time.Second)

	index, ok := parseMP4(data[:headBytes])
	require.True(t, ok)

	assert.Positive(t, stream.Start)
	assert.LessOrEqual(t, stream.Start, 30*time.Second)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(got, data[:index.header]))
	assert.Equal(t, "moof", string(got[index.header+4:index.header+8]), "a fragment follows the header")
}

// TestOpenAtCuesLast covers a WebM file whose Cues lie after its Clusters, which are read from
// where its SeekHead says.
func TestOpenAtCuesLast(t *testing.T) {
	t.Parallel()

	stream, _, server := openAt(t, "cues-end.webm", 12*time.Second)

	assert.Positive(t, stream.Start)
	assert.LessOrEqual(t, stream.Start, 12*time.Second)

	ranges, _ := server.requests()
	assert.Len(t, ranges, 3, "the head, the Cues, then the stream")
}

// TestOpenAtNoIndex covers a file gofi finds no index in, which streams from its start, and an
// offset before the first cue point.
func TestOpenAtNoIndex(t *testing.T) {
	t.Parallel()

	data := bytes.Repeat([]byte("not an indexed format "), 100)
	server := newMediaServer(t, data)
	yt := newFake(t, fakeRule{Match: "--print", Stdout: resolveOutput(t, "mp4", len(data), false)})

	stream, err := newTestSource(t, yt, server).OpenAt(t.Context(), "dQw4w9WgXcQ", 10*time.Second)
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	assert.Zero(t, stream.Start)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data, got))
}

// TestOpenAtFallsBack covers the media gofi leaves to yt-dlp: a URL that needs cookies, and a
// head YouTube refuses. Either streams yt-dlp's download from the start, with the format kept.
func TestOpenAtFallsBack(t *testing.T) {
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

			stream, err := newTestSource(t, yt, server).OpenAt(t.Context(), "dQw4w9WgXcQ", 20*time.Second)
			require.NoError(t, err)

			t.Cleanup(func() { _ = stream.Body.Close() })

			assert.Zero(t, stream.Start)

			got, err := io.ReadAll(stream.Body)
			require.NoError(t, err)
			assert.True(t, bytes.Equal(data, got))
		})
	}
}

// TestOpenAtRefusedCut covers a head YouTube serves and a cut it then refuses, as it now and then
// does: the stream falls back to yt-dlp's download from the start, as [Source.Open] does.
func TestOpenAtRefusedCut(t *testing.T) {
	t.Parallel()

	data := fixture(t, "dash.webm")
	server := newMediaServer(t, data)
	server.refuseAfter(1, http.StatusForbidden)

	yt := newFake(t,
		fakeRule{Match: "--print", Stdout: resolveOutput(t, "webm", len(data), false)},
		fakeRule{Match: "--output - --", Cat: fixturePath(t, "dash.webm")},
	)

	stream, err := newTestSource(t, yt, server).OpenAt(t.Context(), "dQw4w9WgXcQ", 20*time.Second)
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	assert.Zero(t, stream.Start)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data, got), "the download streams the whole file")

	ranges, _ := server.requests()
	assert.Len(t, ranges, 2, "the head was served and the cut refused")
}

// TestOpenAtDecodes covers what the splice is for: ffmpeg decodes the stream from the cue point
// to the end of the file, through stdin, as the registry decodes it.
func TestOpenAtDecodes(t *testing.T) {
	t.Parallel()

	ff, err := audio.FindFFmpeg(audio.DefaultSampleRate)
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	for _, name := range []string{"dash.webm", "dash.m4a"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			stream, _, _ := openAt(t, name, 20*time.Second)

			dec, err := ff.Decode(t.Context(), stream.Body)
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

			decoded := dec.Format.SampleRate.D(frames)
			assert.InDelta(t, (testLength - stream.Start).Seconds(), decoded.Seconds(), 0.5)
		})
	}
}
