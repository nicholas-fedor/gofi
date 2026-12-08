// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// TestBufferedPlaysWholeTrack covers a remote track decoded ahead with nothing stalling. Every
// frame plays in order from the first, without a fade, and the track ends on its last frame with
// no silence after it, so it joins the next track gaplessly. It keeps the decoder's length,
// counts what played and refuses to seek.
func TestBufferedPlaysWholeTrack(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		feed, stream := seqFeed(7, 2500, testRate)
		feed.Decoded.Frames = 2500

		dec, err := NewBuffered(t.Context(), feed)
		require.NoError(t, err)
		assert.Equal(t, 2500, dec.Frames)
		assert.False(t, dec.Seekable)

		buffered, ok := dec.Stream.(*Buffered)
		require.True(t, ok)

		var out [][2]float64

		// Each read finds the buffer refilled, as the device's reads do in real time.
		for more := true; more; {
			synctest.Wait()

			read := make([][2]float64, 300)

			var n int

			n, more = buffered.Stream(read)
			out = append(out, read[:n]...)
		}

		require.Len(t, out, 2500, "the track ends on its last frame")

		for i, frame := range out {
			if frame != [2]float64{float64(i), 7} {
				require.Failf(t, "a frame plays other than decoded", "frame %d is %v", i, frame)
			}
		}

		assert.Zero(t, buffered.Silenced())
		assert.Equal(t, 2500, buffered.Len())
		assert.Equal(t, 2500, buffered.Position())
		require.ErrorIs(t, buffered.Seek(10), audio.ErrNotSeekable)
		require.NoError(t, buffered.Err())

		synctest.Wait()
		assert.True(t, stream.closed, "the decoder is closed once it ends")
		require.NoError(t, buffered.Close())
	})
}

// TestBufferedStallPlaysSilence covers a remote track whose server stalls. The track plays what
// it holds, then silence, which it counts. A read never waits for the server. Once 250 ms has
// arrived again, the track fades back in over 10 ms. The silence does not count as played.
func TestBufferedStallPlaysSilence(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		stopped := make(chan struct{})
		stream := &dripStream{drips: make(chan int), stopped: stopped}
		feed := Feed{Decoded: seqDecoded(stream, testRate), Stop: &stopper{ch: stopped}}

		opened := make(chan *Decoded)

		go func() {
			dec, err := NewBuffered(t.Context(), feed)
			assert.NoError(t, err)

			opened <- dec
		}()

		stream.drips <- 300

		buffered, ok := (<-opened).Stream.(*Buffered)
		require.True(t, ok)

		silent := func(out [][2]float64) bool {
			return !slices.ContainsFunc(out, func(frame [2]float64) bool { return frame != [2]float64{} })
		}

		out := make([][2]float64, 400)
		n, more := buffered.Stream(out)
		require.True(t, more)
		require.Equal(t, 400, n, "a stall still fills the read")
		assert.Equal(t, [2]float64{1, 1}, out[0], "the track starts without a fade")
		assert.Equal(t, [2]float64{1, 1}, out[299])
		assert.True(t, silent(out[300:]), "the stall plays silence")
		assert.EqualValues(t, 100, buffered.Silenced())

		stream.drips <- 100

		synctest.Wait()

		out = make([][2]float64, 50)
		_, _ = buffered.Stream(out)
		assert.True(t, silent(out), "100 ms is too little to start again")

		stream.drips <- 200

		synctest.Wait()

		out = make([][2]float64, 20)
		_, _ = buffered.Stream(out)
		assert.InDelta(t, 0.1, out[0][0], 1e-9, "the audio fades back in")
		assert.Equal(t, [2]float64{1, 1}, out[19])
		assert.EqualValues(t, 150, buffered.Silenced())
		assert.Equal(t, 320, buffered.Position())

		require.NoError(t, buffered.Close())
		assert.True(t, stream.closed)
	})
}

// TestBufferedCloseStopsBlockedRead covers closing a track whose decoder waits on a stalled
// server: Close stops the read, so the decode goroutine ends and closes the decoder instead of
// waiting on.
func TestBufferedCloseStopsBlockedRead(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		stopped := make(chan struct{})
		stream := &dripStream{drips: make(chan int), stopped: stopped}
		feed := Feed{Decoded: seqDecoded(stream, testRate), Stop: &stopper{ch: stopped}}

		go func() { stream.drips <- 250 }()

		dec, err := NewBuffered(t.Context(), feed)
		require.NoError(t, err)

		synctest.Wait()
		require.NoError(t, dec.Stream.Close())
		assert.True(t, stream.closed)
		require.NoError(t, dec.Stream.Close(), "a second close does nothing")
	})
}

// TestBufferedOpenEndsWithContext covers a server that sends nothing before the open gives up:
// the open fails with its context's error and closes the decoder.
func TestBufferedOpenEndsWithContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		stopped := make(chan struct{})
		stream := &blockedStream{stopped: stopped}
		feed := Feed{Decoded: seqDecoded(stream, testRate), Stop: &stopper{ch: stopped}}

		ctx, cancel := context.WithCancel(t.Context())

		go func() {
			synctest.Wait()
			cancel()
		}()

		_, err := NewBuffered(ctx, feed)
		require.ErrorIs(t, err, context.Canceled)
		assert.True(t, stream.closed)
	})
}

// TestBufferedPanicEnds covers a decoder that panics: the track ends with an error instead of
// taking gofi down.
func TestBufferedPanicEnds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dec, err := NewBuffered(t.Context(), Feed{Decoded: seqDecoded(&panicStream{}, testRate), Stop: nil})
		require.NoError(t, err)

		n, ok := dec.Stream.Stream(make([][2]float64, 4))
		assert.Zero(t, n)
		assert.False(t, ok)
		require.ErrorIs(t, dec.Stream.Err(), errDecoderPanic)
		require.NoError(t, dec.Stream.Close())
	})
}

// TestBufferedFailureEnds covers a decoder that fails partway: the frames before the failure
// play, then the track ends with the decoder's error, which the engine reports as the track's
// failure.
func TestBufferedFailureEnds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		feed, stream := seqFeed(1, 1000, testRate)
		stream.failAt = 400

		dec, err := NewBuffered(t.Context(), feed)
		require.NoError(t, err)

		synctest.Wait()
		assert.Len(t, drainAll(dec.Stream, 128), 400)
		require.ErrorIs(t, dec.Stream.Err(), errBroken)
		require.NoError(t, dec.Stream.Close())
	})
}
