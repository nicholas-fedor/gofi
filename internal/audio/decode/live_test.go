// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/flactest"
)

// errGaveUp is the error fakeRedialer returns once it gives up.
var errGaveUp = errors.New("station gone")

// fakeRedialer hands out the feeds the test sends, one per redial, and gives up when the test sends
// an error.
type fakeRedialer struct {
	// feeds receives the next connection.
	feeds chan Feed
	// errs receives the error to give up with.
	errs chan error
	// calls counts the redials.
	calls int
	// mu guards calls.
	mu sync.Mutex
}

// panicStream panics on its first read.
type panicStream struct {
	seqStream
}

// blockedStream waits in Stream until its connection is stopped.
type blockedStream struct {
	seqStream

	// stopped is closed when the connection is stopped.
	stopped chan struct{}
}

// dripStream decodes the frames the test lets through, each at full level on both channels. It
// waits for each delivery until its connection is stopped.
type dripStream struct {
	seqStream

	// drips receives how many frames the next read decodes.
	drips chan int
	// stopped is closed when the connection is stopped.
	stopped chan struct{}
}

// stopper closes a channel.
type stopper struct {
	// ch is closed by Close.
	ch chan struct{}
	// once guards the close.
	once sync.Once
}

// newFakeRedialer returns a [Redialer] that waits for the test.
//
// Returns:
//   - *fakeRedialer: the redialer.
func newFakeRedialer() *fakeRedialer {
	return &fakeRedialer{feeds: make(chan Feed), errs: make(chan error)}
}

// Redial waits for the next feed or error from the test, or for ctx to end.
//
// Parameters:
//   - ctx: ends the wait.
//
// Returns:
//   - Feed: the feed.
//   - error: the test's error, or ctx's.
func (f *fakeRedialer) Redial(ctx context.Context) (Feed, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()

	select {
	case feed := <-f.feeds:
		return feed, nil
	case err := <-f.errs:
		return Feed{}, err
	case <-ctx.Done():
		return Feed{}, ctx.Err()
	}
}

// redials returns how many times the stream redialed.
//
// Returns:
//   - int: the count.
func (f *fakeRedialer) redials() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls
}

// Stream panics.
//
// Returns:
//   - int: nothing, since it panics.
//   - bool: nothing, since it panics.
func (p *panicStream) Stream([][2]float64) (int, bool) {
	panic("corrupt frame")
}

// Stream waits until the connection is stopped and then ends.
//
// Returns:
//   - int: always 0.
//   - bool: always false.
func (b *blockedStream) Stream([][2]float64) (int, bool) {
	<-b.stopped

	return 0, false
}

// Stream waits for the test to send a count of frames and then decodes that many, or ends once the
// connection is stopped.
//
// Parameters:
//   - samples: the frames to fill.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: false once the connection is stopped.
func (d *dripStream) Stream(samples [][2]float64) (int, bool) {
	select {
	case n := <-d.drips:
		n = min(n, len(samples))
		for i := range n {
			samples[i] = [2]float64{1, 1}
		}

		return n, true
	case <-d.stopped:
		return 0, false
	}
}

// Close closes the channel once.
//
// Returns:
//   - error: always nil.
func (s *stopper) Close() error {
	s.once.Do(func() { close(s.ch) })

	return nil
}

// seqFeed returns a feed with a length in frames and a sample rate, whose right channel is the
// feed's ID.
//
// Parameters:
//   - id: the feed's ID.
//   - frames: the length in frames.
//   - rate: the sample rate in Hz.
//
// Returns:
//   - Feed: the feed.
//   - *seqStream: the stream behind it.
func seqFeed(id float64, frames, rate int) (Feed, *seqStream) {
	stream := &seqStream{id: id, frames: frames}

	return Feed{Decoded: seqDecoded(stream, rate), Stop: nil}, stream
}

// seqDecoded wraps stream as a decoder at rate.
//
// Parameters:
//   - stream: the stream.
//   - rate: the sample rate in Hz.
//
// Returns:
//   - *Decoded: the decoder.
func seqDecoded(stream beep.StreamSeekCloser, rate int) *Decoded {
	return &Decoded{
		Stream: stream, Format: beep.Format{SampleRate: beep.SampleRate(rate), NumChannels: 2, Precision: 2},
	}
}

// TestLiveRedials covers a live stream through a dropped connection.
//
// It plays the first connection's frames, then silence while it redials and reports reconnecting,
// and then the new connection's frames. The ended connection's decoder is closed off the audio
// thread, and Close stops the stream and closes the decoder in use.
func TestLiveRedials(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		redialer := newFakeRedialer()
		first, firstStream := seqFeed(1, 300, testRate)

		dec := NewLive(t.Context(), first, redialer)
		live, ok := dec.Stream.(*Live)
		require.True(t, ok)

		assert.False(t, dec.Seekable)
		assert.Zero(t, dec.Frames)

		synctest.Wait()
		assert.True(t, live.Reconnecting(), "the first connection ended")
		assert.True(t, firstStream.closed, "the ended connection is closed")
		assert.Equal(t, 1, redialer.redials())

		out := make([][2]float64, 500)
		n, ok := live.Stream(out)
		require.True(t, ok)
		require.Equal(t, 500, n)
		assert.Equal(t, [2]float64{299, 1}, out[299], "the buffered frames play out")
		assert.Equal(t, [2]float64{}, out[300], "then silence while the stream redials")
		assert.Equal(t, [2]float64{}, out[499])

		second, secondStream := seqFeed(2, 5000, testRate)
		redialer.feeds <- second

		synctest.Wait()
		assert.False(t, live.Reconnecting(), "the new connection plays")

		n, ok = live.Stream(out[:20])
		require.True(t, ok)
		require.Equal(t, 20, n)
		assert.InDelta(t, 0.2, out[0][1], 1e-9, "the new connection fades in")
		assert.Equal(t, [2]float64{10, 2}, out[10])
		assert.Equal(t, [2]float64{19, 2}, out[19])

		require.NoError(t, live.Close())
		require.NoError(t, live.Close(), "a second close is harmless")
		assert.True(t, secondStream.closed)
		require.NoError(t, live.Err())
	})
}

// TestLiveFillsBeforePlaying covers a connection that delivers its audio in small pieces.
//
// The stream plays silence until it holds 250 ms of audio, at the start and again after it runs
// dry. Its audio then never comes out in fragments broken by silence. Each time its audio starts,
// it fades in over 10 ms.
func TestLiveFillsBeforePlaying(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		stopped := make(chan struct{})
		stream := &dripStream{drips: make(chan int), stopped: stopped}
		feed := Feed{Decoded: seqDecoded(stream, testRate), Stop: &stopper{ch: stopped}}

		live, ok := NewLive(t.Context(), feed, newFakeRedialer()).Stream.(*Live)
		require.True(t, ok)

		// pull reads as many frames as it is told, which a live stream always fills, and returns
		// them.
		pull := func(frames int) [][2]float64 {
			out := make([][2]float64, frames)
			n, more := live.Stream(out)
			require.True(t, more)
			require.Equal(t, frames, n)

			return out
		}

		silent := func(out [][2]float64) bool {
			return !slices.ContainsFunc(out, func(frame [2]float64) bool { return frame != [2]float64{} })
		}

		stream.drips <- 100

		synctest.Wait()
		assert.True(t, silent(pull(50)), "100 ms is too little to start")

		stream.drips <- 200

		synctest.Wait()

		out := pull(300)
		assert.InDelta(t, 0.1, out[0][0], 1e-9, "the audio fades in")
		assert.InDelta(t, 0.5, out[4][0], 1e-9)
		assert.Equal(t, [2]float64{1, 1}, out[9], "at full level after 10 ms")
		assert.Equal(t, [2]float64{1, 1}, out[299], "the 300 ms held play")

		assert.True(t, silent(pull(10)), "the stream ran dry")

		stream.drips <- 100

		synctest.Wait()
		assert.True(t, silent(pull(10)), "100 ms is too little to start again")

		stream.drips <- 200

		synctest.Wait()

		out = pull(20)
		assert.InDelta(t, 0.1, out[0][0], 1e-9, "the audio fades in again")
		assert.Equal(t, [2]float64{1, 1}, out[19])

		require.NoError(t, live.Close())
	})
}

// TestLiveGivesUp covers a stream whose [Redialer] gives up. The buffered frames still play, and
// then the stream ends with the error of the redial, which the engine reports as the track's
// failure.
func TestLiveGivesUp(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		redialer := newFakeRedialer()
		first, _ := seqFeed(1, 100, testRate)

		dec := NewLive(t.Context(), first, redialer)
		live, ok := dec.Stream.(*Live)
		require.True(t, ok)

		synctest.Wait()
		redialer.errs <- errGaveUp

		synctest.Wait()
		assert.False(t, live.Reconnecting())

		out := make([][2]float64, 60)
		n, ok := live.Stream(out)
		assert.Equal(t, 60, n)
		assert.True(t, ok)

		n, ok = live.Stream(out)
		assert.Equal(t, 40, n, "the last buffered frames play")
		assert.True(t, ok)

		n, ok = live.Stream(out)
		assert.Zero(t, n)
		assert.False(t, ok, "then the stream ends")
		require.ErrorIs(t, live.Err(), errGaveUp)
		require.NoError(t, live.Close())
	})
}

// TestLiveResamples covers a new connection at another rate, which plays at the stream's rate,
// taking twice as many frames at half the rate.
func TestLiveResamples(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		redialer := newFakeRedialer()
		first, _ := seqFeed(1, 0, testRate)

		dec := NewLive(t.Context(), first, redialer)
		live, ok := dec.Stream.(*Live)
		require.True(t, ok)

		synctest.Wait()

		second, _ := seqFeed(2, 100, testRate/2)
		redialer.feeds <- second

		synctest.Wait()

		live.mu.Lock()
		size := live.size
		live.mu.Unlock()

		assert.InDelta(t, 200, size, 8, "the half-rate connection fills twice its frames")
		require.NoError(t, live.Close())
	})
}

// TestLiveNextSong covers a connection that goes on with another song, in the same format or with another
// sample rate and channel count. The song plays at the stream's rate, and the connection stays until it
// ends.
func TestLiveNextSong(t *testing.T) {
	t.Parallel()

	// song returns a FLAC file of two blocks in which each channel has a level of its own.
	song := func(rate int, levels ...int16) []byte {
		made := flactest.File{
			Sample:   func(_, channel int) int16 { return levels[channel] },
			Metadata: nil, Rate: rate, Channels: len(levels), BlockSize: flacBlock, Samples: 2 * flacBlock,
		}

		file, _ := made.Encode()

		return file
	}

	const half, quarter, eighth = 1 << 14, 1 << 13, 1 << 12

	tests := map[string]struct {
		next   []byte
		blocks int
		want   [2]float64
	}{
		"same format":    {next: song(44_100, quarter), blocks: 2, want: [2]float64{0.25, 0.25}},
		"another format": {next: song(22_050, quarter, eighth), blocks: 4, want: [2]float64{0.25, 0.125}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				src := streamOnly{Reader: bytes.NewReader(append(song(44_100, half), tt.next...))}

				first, err := Decode(t.Context(), src, audio.CodecFLAC)
				require.NoError(t, err)

				redialer := newFakeRedialer()

				live, ok := NewLive(t.Context(), Feed{Decoded: first, Stop: nil}, redialer).Stream.(*Live)
				require.True(t, ok)

				synctest.Wait()

				live.mu.Lock()
				size := live.size
				live.mu.Unlock()

				require.InDelta(t, (2+tt.blocks)*flacBlock, size, 8, "both songs play whole")
				assert.Equal(t, 1, redialer.redials(), "only the end of the connection redials")

				played := make([][2]float64, size)
				filled, ok := live.Stream(played)
				require.True(t, ok)
				require.Equal(t, size, filled)

				// The first song has faded in by the end of its first block.
				assert.InDeltaSlice(t, []float64{0.5, 0.5}, played[flacBlock][:], 1e-3)
				assert.InDeltaSlice(t, tt.want[:], played[3*flacBlock][:], 1e-3)

				require.NoError(t, live.Close())
			})
		})
	}
}

// TestLiveCloseStopsBlockedRead covers closing a stream whose decoder waits on a stalled
// connection. Close stops the connection, and the decode goroutine ends instead of waiting on.
func TestLiveCloseStopsBlockedRead(t *testing.T) {
	t.Parallel()

	stopped := make(chan struct{})
	stream := &blockedStream{stopped: stopped}
	feed := Feed{Decoded: seqDecoded(stream, testRate), Stop: &stopper{ch: stopped}}

	dec := NewLive(t.Context(), feed, newFakeRedialer())

	out := make([][2]float64, 10)
	n, ok := dec.Stream.Stream(out)
	assert.Equal(t, 10, n, "a stalled connection plays silence")
	assert.True(t, ok)

	require.NoError(t, dec.Stream.Close())
	assert.True(t, stream.closed)
}

// TestLivePanicEnds covers a decoder that panics, which ends the stream with an error instead of
// taking gofi down.
func TestLivePanicEnds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		feed := Feed{Decoded: seqDecoded(&panicStream{}, testRate), Stop: nil}
		dec := NewLive(t.Context(), feed, newFakeRedialer())

		synctest.Wait()

		n, ok := dec.Stream.Stream(make([][2]float64, 4))
		assert.Zero(t, n)
		assert.False(t, ok)
		require.ErrorIs(t, dec.Stream.Err(), errLivePanic)
		require.NoError(t, dec.Stream.Close())
	})
}

// TestLiveFixedAnswers covers what a live stream reports about seeking. Its length and its
// position are 0, and it refuses a seek.
func TestLiveFixedAnswers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		first, _ := seqFeed(1, 0, testRate)
		live, ok := NewLive(t.Context(), first, newFakeRedialer()).Stream.(*Live)
		require.True(t, ok)

		assert.Zero(t, live.Len())
		assert.Zero(t, live.Position())
		require.ErrorIs(t, live.Seek(10), audio.ErrNotSeekable)
		require.NoError(t, live.Close())
	})
}
