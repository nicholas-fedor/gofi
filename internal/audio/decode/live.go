// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/resample"
)

// Feed is one connection of a live stream: its decoder, and what stops the decoder's reads.
type Feed struct {
	// Decoded decodes the connection's audio.
	Decoded *Decoded
	// Stop ends the connection from another goroutine, so that a read waiting on the network
	// returns. It may close the read-ahead the decoder reads, for example. Nil when nothing can
	// wait.
	Stop io.Closer
}

// Redialer reopens a live stream after its connection ends, such as an internet radio station
// whose connection dropped.
type Redialer interface {
	// Redial connects to the stream again and returns the new connection's feed. It retries as
	// its source sees fit. It returns an error once the source gives up or ctx ends.
	Redial(ctx context.Context) (Feed, error)
}

// Live plays a live stream that outlasts its connections. A goroutine of its own decodes the
// stream into a bounded buffer of frames. The audio thread only copies frames out of it, so the
// audio thread never waits on the network or on a decoder. The stream plays silence until the
// buffer holds 250 ms of audio, at the start and again whenever it runs dry, so a connection
// that delivers in small pieces never plays as fragments broken by silence. Each time the audio
// starts, it fades in over 10 ms. When a connection ends, the goroutine redials while the buffer
// plays out. Then the stream plays silence until the new connection's audio arrives. When the
// redialer gives up, the stream ends with its error once the buffer has played out.
type Live struct {
	// redialer reopens the stream after its connection ends.
	redialer Redialer
	// err is why the stream gave up.
	err error
	// stop ends the connection being decoded, for Close.
	stop io.Closer
	// cancel stops the decode goroutine.
	cancel context.CancelFunc
	// space wakes the decode goroutine when the audio thread frees room in ring. It holds at most
	// one wake-up.
	space chan struct{}
	// finished is closed when the decode goroutine returns.
	finished chan struct{}
	// ring holds the decoded frames not yet played, oldest at head.
	ring [][2]float64
	// format is the stream's format. Each new connection is resampled to its rate.
	format beep.Format
	// closeOnce makes Close safe to call twice.
	closeOnce sync.Once
	// mu guards err, stop, ring, head, size, faded, playing and ended.
	mu sync.Mutex
	// head is the index in ring of the oldest frame.
	head int
	// size is how many frames ring holds.
	size int
	// fill is how many frames ring must hold before the stream plays them.
	fill int
	// fade is how many frames the audio fades in over each time it starts.
	fade int
	// faded is how many frames have played since the audio last started.
	faded int
	// reconnecting reports whether the connection ended and the stream is being redialed.
	reconnecting atomic.Bool
	// playing reports whether the stream plays its buffered frames, rather than silence while
	// the buffer fills.
	playing bool
	// ended reports that the stream gave up, so ring holds its last frames.
	ended bool
}

// Buffering of a live stream.
const (
	// liveBuffer is how much decoded audio a live stream buffers ahead of the audio thread.
	liveBuffer = time.Second
	// liveFill is how much audio the buffer holds before the stream plays it, which outlasts the
	// gaps between the pieces a station delivers.
	liveFill = 250 * time.Millisecond
	// liveFade is how long the audio fades in each time it starts, so it never starts partway
	// through a waveform at full level.
	liveFade = 10 * time.Millisecond
)

// errLivePanic is the error a live stream ends with when its decoder panics.
var errLivePanic = errors.New("live stream decoder panicked")

var _ beep.StreamSeekCloser = (*Live)(nil)

// NewLive starts decoding a live stream from its first connection and returns the stream as a
// decoder, which the caller closes. It never seeks.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays, including every redial.
//   - feed: the first connection.
//   - redialer: reopens the stream after a connection ends.
//
// Returns:
//   - *Decoded: the stream, in the first connection's format, with no length.
func NewLive(ctx context.Context, feed Feed, redialer Redialer) *Decoded {
	ctx, cancel := context.WithCancel(ctx)
	format := feed.Decoded.Format
	rate := int(format.SampleRate)
	frames := max(audio.FrameCount(liveBuffer, rate), chunkFrames)

	live := &Live{
		redialer: redialer, err: nil, stop: feed.Stop, cancel: cancel, space: make(chan struct{}, 1),
		finished: make(chan struct{}), ring: make([][2]float64, frames),
		format: format, closeOnce: sync.Once{}, mu: sync.Mutex{}, head: 0, size: 0,
		fill: min(audio.FrameCount(liveFill, rate), frames), fade: max(audio.FrameCount(liveFade, rate), 1),
		faded: 0, reconnecting: atomic.Bool{}, playing: false, ended: false,
	}

	go live.run(ctx, feed)

	return &Decoded{
		Stream: live, Warnings: feed.Decoded.Warnings, Format: format, Frames: 0,
		Seekable: false, Live: nil,
	}
}

// Close stops the decode goroutine and ends the connection it decodes. It waits for the
// goroutine to finish. Call it only once no Stream call is in flight.
//
// Returns:
//   - error: always nil. A failure closing a connection leaves nothing to recover.
func (l *Live) Close() error {
	l.closeOnce.Do(func() {
		l.cancel()

		l.mu.Lock()

		stop := l.stop
		l.mu.Unlock()

		if stop != nil {
			_ = stop.Close()
		}

		<-l.finished
	})

	return nil
}

// Err returns why the stream gave up.
//
// Returns:
//   - error: the redialer's last error, or nil while the stream plays.
func (l *Live) Err() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.err
}

// Len returns 0, because a live stream has no length.
//
// Returns:
//   - int: 0.
func (l *Live) Len() int {
	return 0
}

// Position returns 0, because a live stream has no position to seek to.
//
// Returns:
//   - int: 0.
func (l *Live) Position() int {
	return 0
}

// Reconnecting reports whether the stream's connection ended and it is being redialed.
//
// Returns:
//   - bool: true from the end of a connection until the next one connects.
func (l *Live) Reconnecting() bool {
	return l.reconnecting.Load()
}

// Seek refuses, because a live stream cannot seek.
//
// Returns:
//   - error: [audio.ErrNotSeekable].
func (l *Live) Seek(int) error {
	return audio.ErrNotSeekable
}

// Stream fills samples from the buffer, with silence for what the buffer lacks or while it
// fills. So the audio thread never waits. It copies at most 1,024 frames per lock hold.
//
// Parameters:
//   - samples: where the frames go.
//
// Returns:
//   - int: how many frames were written, which is all of them until the stream ends.
//   - bool: false once the stream gave up and its last frames have played.
func (l *Live) Stream(samples [][2]float64) (int, bool) {
	filled := 0
	ended := false

	for filled < len(samples) {
		l.mu.Lock()

		taken := l.takeLocked(samples[filled:min(len(samples), filled+chunkFrames)])

		ended = l.ended && l.size == 0

		l.mu.Unlock()

		filled += taken

		if taken == 0 {
			break
		}
	}

	if filled > 0 {
		select {
		case l.space <- struct{}{}:
		default:
		}
	}

	switch {
	case filled == len(samples):
		return filled, true
	case ended:
		return filled, filled > 0
	default:
		clear(samples[filled:])

		return len(samples), true
	}
}

// decode decodes one connection into the buffer until the connection ends or ctx ends.
//
// Parameters:
//   - ctx: ends the decoding.
//   - stream: the connection's frames, at the stream's rate.
//   - scratch: where each chunk is decoded before it goes into the buffer.
func (l *Live) decode(ctx context.Context, stream beep.Streamer, scratch [][2]float64) {
	for {
		room := l.room(ctx)
		if room == 0 {
			return
		}

		read, ok := stream.Stream(scratch[:min(room, len(scratch))])

		l.push(scratch[:read])

		// A decoder that makes no progress has ended, so a broken one cannot spin.
		if !ok || read == 0 {
			return
		}
	}
}

// fail ends the stream with err once the buffer has played out.
//
// Parameters:
//   - err: why the stream gave up.
func (l *Live) fail(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.err, l.ended = err, true
}

// run decodes connection after connection until the redialer gives up or ctx ends. A decoder
// that panics ends the stream rather than gofi.
//
// Parameters:
//   - ctx: ends the stream.
//   - feed: the first connection.
func (l *Live) run(ctx context.Context, feed Feed) {
	defer close(l.finished)

	defer func() {
		cause := recover()
		if cause != nil {
			l.fail(fmt.Errorf("%w: %v", errLivePanic, cause))
		}
	}()

	scratch := make([][2]float64, 0, chunkFrames)[:chunkFrames]
	stream := l.streamer(feed.Decoded)

	for {
		l.decode(ctx, stream, scratch)

		// The connection has ended, so its decoder is closed here, off the audio thread. The
		// reason is logged here for the same reason.
		zerolog.Ctx(ctx).Debug().Err(feed.Decoded.Stream.Err()).Msg("a live stream's connection ended")

		_ = feed.Decoded.Stream.Close()

		if ctx.Err() != nil {
			return
		}

		l.reconnecting.Store(true)

		next, err := l.redialer.Redial(ctx)
		if err != nil {
			l.fail(fmt.Errorf("redial: %w", err))
			l.reconnecting.Store(false)

			return
		}

		if !l.use(ctx, next) {
			return
		}

		feed, stream = next, l.streamer(next.Decoded)
		l.reconnecting.Store(false)
	}
}

// streamer returns a connection's frames at the stream's rate.
//
// Parameters:
//   - dec: the connection's decoder.
//
// Returns:
//   - beep.Streamer: the decoder, resampled when its rate differs from the stream's.
//
//nolint:ireturn // A resampled and an unresampled decoder are different types behind one interface.
func (l *Live) streamer(dec *Decoded) beep.Streamer {
	if dec.Format.SampleRate == l.format.SampleRate {
		return dec.Stream
	}

	return resample.New(dec.Format.SampleRate, l.format.SampleRate, dec.Stream)
}

// use makes feed the connection Close ends. If the stream is closing, use closes feed instead.
//
// Parameters:
//   - ctx: ends the stream.
//   - feed: the new connection.
//
// Returns:
//   - bool: whether feed is in use.
func (l *Live) use(ctx context.Context, feed Feed) bool {
	l.mu.Lock()

	// Close cancels ctx before it reads stop, so a feed set here is one Close will end.
	closing := ctx.Err() != nil
	if !closing {
		l.stop = feed.Stop
	}

	l.mu.Unlock()

	if closing {
		_ = feed.Decoded.Stream.Close()
	}

	return !closing
}
