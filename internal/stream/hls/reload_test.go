// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"bytes"
	"io"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/stream/hls/playlist"
)

// liveTarget is the target duration of the tests' live playlists, in seconds.
const liveTarget = 6

// growing is a live playlist page that lists three segments and gains one on each load. On its Nth
// load it lists segments N to N+2.
//
// Parameters:
//   - hit: the number of the load, from 1.
//
// Returns:
//   - int: the HTTP status.
//   - []byte: the playlist.
func growing(hit int, _ *http.Request) (int, []byte) {
	return http.StatusOK, []byte(livePlaylist(hit, 3, liveTarget))
}

// readSegments reads n segments of frames silent frames each from a stream.
//
// Parameters:
//   - t: the test.
//   - stream: the stream.
//   - n: how many segments to read.
//   - frames: the silent frames in each.
func readSegments(t *testing.T, stream io.Reader, n, frames int) {
	t.Helper()

	got := make([]byte, n*len(silentFrames(frames)))

	_, err := io.ReadFull(stream, got)
	require.NoError(t, err)
	assert.Equal(t, silentFrames(n*frames), got)
}

// TestLiveEdge covers where reading starts in a live playlist. That is three target durations from
// its end, or its start when it is shorter.
func TestLiveEdge(t *testing.T) {
	t.Parallel()

	six := func(n int) []playlist.Segment {
		segments := make([]playlist.Segment, 0, n)
		for range n {
			segments = append(segments, playlist.Segment{
				URI: nil, Title: "", Duration: 6 * time.Second, Sequence: 0, Offset: -1, Length: 0, Gap: false,
			})
		}

		return segments
	}

	assert.Equal(t, 7, liveEdge(six(10), 6*time.Second))
	assert.Equal(t, 0, liveEdge(six(3), 6*time.Second))
	assert.Equal(t, 0, liveEdge(six(2), 6*time.Second))
	assert.Equal(t, 0, liveEdge(nil, 6*time.Second))

	assert.Equal(t, 0, startAt(&playlist.Media{Segments: six(10), Init: nil, Target: 6 * time.Second, Ended: true}))
	assert.Equal(t, 7, startAt(&playlist.Media{Segments: six(10), Init: nil, Target: 6 * time.Second, Ended: false}))
}

// TestStartFrom covers where a playlist that ends starts for a start partway through:
//   - the segment that holds it, with that segment's start.
//   - the last segment, for a start past the end.
//   - the first, for no segments.
func TestStartFrom(t *testing.T) {
	t.Parallel()

	segments := []playlist.Segment{
		{URI: nil, Title: "", Duration: 4 * time.Second, Sequence: 0, Offset: -1, Length: 0, Gap: false},
		{URI: nil, Title: "", Duration: 4 * time.Second, Sequence: 1, Offset: -1, Length: 0, Gap: false},
		{URI: nil, Title: "", Duration: 2 * time.Second, Sequence: 2, Offset: -1, Length: 0, Gap: false},
	}

	tests := []struct {
		// at is where to start.
		at time.Duration
		// index is the segment expected.
		index int
		// begins is where it starts.
		begins time.Duration
	}{
		{at: 0, index: 0, begins: 0},
		{at: 3999 * time.Millisecond, index: 0, begins: 0},
		{at: 4 * time.Second, index: 1, begins: 4 * time.Second},
		{at: 9 * time.Second, index: 2, begins: 8 * time.Second},
		{at: time.Minute, index: 2, begins: 8 * time.Second},
	}

	for _, tt := range tests {
		index, begins := startFrom(segments, tt.at)
		assert.Equal(t, tt.index, index, "%s", tt.at)
		assert.Equal(t, tt.begins, begins, "%s", tt.at)
	}

	index, begins := startFrom(nil, time.Second)
	assert.Zero(t, index)
	assert.Zero(t, begins)
	assert.Equal(t, 10*time.Second, playLength(segments))
}

// TestOpenPartway covers opening a playlist that ends partway through. Reading starts at the
// segment that contains the start, which the stream reports with the playlist's length.
func TestOpenPartway(t *testing.T) {
	t.Parallel()

	fake := newFake(segmentPages(map[string]page{"/index.m3u8": text(vodPlaylist)}, 0, 2, 2))
	opts := Options{Title: nil, UserAgent: "", Start: 7 * time.Second, Fragmented: false}

	stream, err := Open(t.Context(), fake.client(), fakeBase+"/index.m3u8", opts)
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Close() })

	assert.Equal(t, 6*time.Second, stream.Start())
	assert.Equal(t, 18*time.Second, stream.Length())

	readSegments(t, stream, 2, 2)
	assert.Zero(t, fake.requests("/seg0.mp3"))
}

// TestLiveStartsAtEdge covers opening a live playlist of ten segments, which starts reading three
// segments from its end.
func TestLiveStartsAtEdge(t *testing.T) {
	t.Parallel()

	fake := newFake(segmentPages(map[string]page{"/live.m3u8": text(livePlaylist(100, 10, liveTarget))}, 100, 109, 2))

	stream, err := Open(t.Context(), fake.client(), fakeBase+"/live.m3u8", Options{Title: nil, UserAgent: "", Start: 0, Fragmented: false})
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Close() })

	readSegments(t, stream, 3, 2)

	assert.Zero(t, fake.requests("/seg106.mp3"))
	assert.Equal(t, 1, fake.requests("/seg107.mp3"))
	assert.Equal(t, 1, fake.requests("/seg109.mp3"))
}

// TestReloadPaces covers following a live playlist that gains a segment on each load. Once the
// segments queued are read, the playlist reloads a target duration after its last load, and the new
// segment plays next.
func TestReloadPaces(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake(segmentPages(map[string]page{"/live.m3u8": growing}, 0, 10, 2))
		titles := &titleLog{}

		start := time.Now()

		stream, err := Open(t.Context(), fake.client(), fakeBase+"/live.m3u8", Options{Title: titles.add, UserAgent: "", Start: 0, Fragmented: false})
		require.NoError(t, err)

		defer func() { _ = stream.Close() }()

		readSegments(t, stream, 6, 2)

		loads := fake.times("/live.m3u8")
		require.Len(t, loads, 4)

		for i, at := range loads {
			assert.Equal(t, time.Duration(i)*liveTarget*time.Second, at.Sub(start), "load %d", i)
		}

		assert.Equal(t, []string{"Song 0", "Song 1", "Song 2", "Song 3", "Song 4", "Song 5"}, titles.all())
	})
}

// TestReloadStale covers a live playlist that stops gaining segments. After a load that finds
// nothing new, the next waits half a target duration. The stream gives up with ErrStale four target
// durations after the last new segment, so it can be opened again.
func TestReloadStale(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake(segmentPages(map[string]page{"/live.m3u8": text(livePlaylist(0, 3, liveTarget))}, 0, 2, 2))
		start := time.Now()

		stream, err := Open(t.Context(), fake.client(), fakeBase+"/live.m3u8", Options{Title: nil, UserAgent: "", Start: 0, Fragmented: false})
		require.NoError(t, err)

		defer func() { _ = stream.Close() }()

		readSegments(t, stream, 3, 2)

		_, err = stream.Read(make([]byte, 16))
		require.ErrorIs(t, err, errStale)
		assert.False(t, stream.Ended())

		loads := fake.times("/live.m3u8")
		require.NotEmpty(t, loads)
		assert.Equal(t, 6*time.Second, loads[1].Sub(start), "the first reload waits a target duration")
		assert.Equal(t, 3*time.Second, loads[2].Sub(loads[1]), "an unchanged playlist reloads at half of it")
		assert.Equal(t, staleTargets*liveTarget*time.Second, loads[len(loads)-1].Sub(start))
	})
}

// TestReloadEnds covers a live event that ends, in which the reload that brings EXT-X-ENDLIST
// queues its last segments, and the stream ends with a bare io.EOF after them.
func TestReloadEnds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		playlist := func(hit int, _ *http.Request) (int, []byte) {
			if hit == 0 {
				return http.StatusOK, []byte(livePlaylist(0, 3, liveTarget))
			}

			return http.StatusOK, []byte(livePlaylist(0, 4, liveTarget) + "#EXT-X-ENDLIST\n")
		}

		fake := newFake(segmentPages(map[string]page{"/live.m3u8": playlist}, 0, 3, 2))

		stream, err := Open(t.Context(), fake.client(), fakeBase+"/live.m3u8", Options{Title: nil, UserAgent: "", Start: 0, Fragmented: false})
		require.NoError(t, err)

		defer func() { _ = stream.Close() }()

		got, err := io.ReadAll(stream)
		require.NoError(t, err)
		assert.Equal(t, silentFrames(8), got)
		assert.True(t, stream.Ended())

		read, err := stream.Read(make([]byte, 1))
		assert.Zero(t, read)
		assert.Same(t, io.EOF, err, "the end stays a bare io.EOF")
	})
}

// TestReloadRefuses covers reloads that fail. A playlist that starts encrypting its segments is
// refused. One the server stops sending ends the stream with its status.
func TestReloadRefuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// reload is what the playlist's reloads serve.
		reload page
		// err is the error expected.
		err error
	}{
		{name: "encrypted", reload: text(livePlaylist(1, 2, liveTarget) + "#EXT-X-KEY:METHOD=AES-128,URI=\"k\"\n"), err: playlist.ErrEncrypted},
		{name: "gone", reload: status(http.StatusServiceUnavailable), err: errRefused},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				playlist := func(hit int, req *http.Request) (int, []byte) {
					if hit == 0 {
						return http.StatusOK, []byte(livePlaylist(0, 3, liveTarget))
					}

					return tt.reload(hit, req)
				}

				fake := newFake(segmentPages(map[string]page{"/live.m3u8": playlist}, 0, 5, 2))

				stream, err := Open(t.Context(), fake.client(), fakeBase+"/live.m3u8", Options{Title: nil, UserAgent: "", Start: 0, Fragmented: false})
				require.NoError(t, err)

				defer func() { _ = stream.Close() }()

				readSegments(t, stream, 3, 2)

				_, err = stream.Read(make([]byte, 16))
				require.ErrorIs(t, err, tt.err)
			})
		})
	}
}

// TestCloseDuringReload covers closing a stream whose reader waits for the next reload, which
// returns at once with an error rather than waiting out the target duration.
func TestCloseDuringReload(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake(segmentPages(map[string]page{"/live.m3u8": growing}, 0, 10, 2))

		stream, err := Open(t.Context(), fake.client(), fakeBase+"/live.m3u8", Options{Title: nil, UserAgent: "", Start: 0, Fragmented: false})
		require.NoError(t, err)

		readSegments(t, stream, 3, 2)

		start := time.Now()
		done := make(chan error, 1)

		go func() {
			_, readErr := stream.Read(make([]byte, 16))
			done <- readErr
		}()

		synctest.Wait()
		require.NoError(t, stream.Close())

		require.ErrorIs(t, <-done, errClosed)
		assert.Zero(t, time.Since(start), "the read did not wait for the reload")
		assert.Equal(t, 1, fake.requests("/live.m3u8"))

		_, err = stream.Read(make([]byte, 1))
		require.ErrorIs(t, err, errClosed)
		require.NoError(t, stream.Close(), "closing twice is harmless")
	})
}

// TestQueueSkipsKnown covers a reload that repeats segments already queued, of which only the new
// ones are queued, and a playlist that went back, which is taken as unchanged.
func TestQueueSkipsKnown(t *testing.T) {
	t.Parallel()

	stream := &Stream{}
	list := func(first, count int) *playlist.Media {
		parsed, err := playlist.Parse(mustURL(t, fakeBase+"/index.m3u8"), []byte(livePlaylist(first, count, liveTarget)))
		require.NoError(t, err)
		require.NotNil(t, parsed.Media)

		return parsed.Media
	}

	assert.True(t, stream.queue(list(0, 3), 0))
	assert.True(t, stream.queue(list(1, 3), 0))
	assert.False(t, stream.queue(list(0, 2), 0))
	require.Len(t, stream.pending, 4)

	var sequences bytes.Buffer
	for _, next := range stream.pending {
		sequences.WriteByte(byte('0' + next.Sequence))
	}

	assert.Equal(t, "0123", sequences.String())
}
