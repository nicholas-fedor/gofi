// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/gopxl/beep/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/resample"
)

// Feed is one connection of a remote stream, with its decoder and what stops the decoder's reads.
type Feed struct {
	// Decoded decodes the connection's audio.
	Decoded *Decoded
	// Stop ends the connection from another goroutine, so that a read waiting on the network
	// returns, and may close the read-ahead the decoder reads. It is nil when nothing can wait.
	Stop io.Closer
}

// Redialer reopens a live stream after its connection ends, such as an internet radio station whose
// connection dropped.
type Redialer interface {
	// Redial connects to the stream again and returns the new connection's feed, retrying as its
	// source sees fit. It returns an error once the source gives up or ctx ends.
	Redial(ctx context.Context) (Feed, error)
}

// Live plays a live stream that outlasts its connections.
//
// A goroutine of its own decodes the stream into a bounded buffer of frames. The audio thread only
// copies frames out of it, so it never waits on the network or on a decoder.
//
// The stream plays silence until the buffer holds 250 ms of audio, at the start and again whenever
// it runs dry, so a connection that delivers in small pieces never plays as fragments broken by
// silence. Each time the audio starts, it fades in over 10 ms.
//
// A connection can change its audio format between songs. The stream plays on at its first rate.
//
// When a connection ends, the goroutine redials while the buffer plays out. Then the stream plays
// silence until the new connection's audio arrives. When the [Redialer] gives up, the stream ends
// with its error once the buffer has played out.
type Live struct {
	// frameBuffer holds the decoded frames and plays them to the audio thread.
	*frameBuffer

	// redialer reopens the stream after its connection ends.
	redialer Redialer
	// stop ends the connection being decoded, for Close.
	stop io.Closer
	// cancel stops the decode goroutine.
	cancel context.CancelFunc
	// finished is closed when the decode goroutine returns.
	finished chan struct{}
	// format is the stream's format. Audio at another rate is resampled to its rate.
	format beep.Format
	// closeOnce makes Close safe to call twice.
	closeOnce sync.Once
	// stopMu guards stop.
	stopMu sync.Mutex
}

// errLivePanic is the error a live stream ends with when its decoder panics.
var errLivePanic = errors.New("live stream decoder panicked")

var _ beep.StreamSeekCloser = (*Live)(nil)

// NewLive starts decoding a live stream from its first connection and returns the stream as a
// decoder that never seeks and that the caller closes.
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

	live := &Live{
		frameBuffer: newFrameBuffer(format), redialer: redialer, stop: feed.Stop, cancel: cancel,
		finished: make(chan struct{}), format: format, closeOnce: sync.Once{}, stopMu: sync.Mutex{},
	}

	go live.run(ctx, feed)

	return &Decoded{
		Stream: live, Format: format, Frames: 0,
		Seekable: false, Live: nil, Damaged: nil, Revision: 0,
	}
}

// Close stops the decode goroutine and ends the connection it decodes, and waits for the goroutine
// to finish. Call it only once no Stream call is in flight.
//
// Returns:
//   - error: always nil. A failure closing a connection leaves nothing to recover.
func (l *Live) Close() error {
	l.closeOnce.Do(func() {
		l.cancel()

		l.stopMu.Lock()

		stop := l.stop
		l.stopMu.Unlock()

		if stop != nil {
			_ = stop.Close()
		}

		<-l.finished
	})

	return nil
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
	return l.draining.Load()
}

// Seek refuses, because a live stream cannot seek.
//
// Returns:
//   - error: [audio.ErrNotSeekable].
func (l *Live) Seek(int) error {
	return audio.ErrNotSeekable
}

// run decodes connection after connection until the [Redialer] gives up or the context ends. A
// decoder that panics ends the stream rather than gofi.
//
// Parameters:
//   - ctx: ends the stream.
//   - feed: the first connection.
func (l *Live) run(ctx context.Context, feed Feed) {
	defer close(l.finished)

	defer func() {
		cause := recover()
		if cause != nil {
			l.end(fmt.Errorf("%w: %v", errLivePanic, cause))
		}
	}()

	scratch := make([][2]float64, 0, chunkFrames)[:chunkFrames]

	for {
		l.decode(ctx, l.streamer(feed.Decoded), scratch)

		if feed.Decoded.resume() {
			continue
		}

		// The connection has ended, so its decoder is closed here, off the audio thread. The reason
		// is logged here for the same reason.
		zerolog.Ctx(ctx).Debug().Err(feed.Decoded.Stream.Err()).Msg("a live stream's connection ended")

		_ = feed.Decoded.Stream.Close()

		if ctx.Err() != nil {
			return
		}

		l.draining.Store(true)

		next, err := l.redialer.Redial(ctx)
		if err != nil {
			l.end(fmt.Errorf("redial: %w", err))
			l.draining.Store(false)

			return
		}

		if !l.use(ctx, next) {
			return
		}

		feed = next

		l.draining.Store(false)
	}
}

// streamer returns a connection's next frames at the stream's rate.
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
	l.stopMu.Lock()

	// Close cancels ctx before it reads stop, so a feed set here is one Close will end.
	closing := ctx.Err() != nil
	if !closing {
		l.stop = feed.Stop
	}

	l.stopMu.Unlock()

	if closing {
		_ = feed.Decoded.Stream.Close()
	}

	return !closing
}
