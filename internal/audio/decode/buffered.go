// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Buffered plays a remote track that ends, such as a media server's song or a podcast episode.
//
// A goroutine of its own decodes the track into a bounded buffer of frames, 1 second ahead of the
// audio thread. The audio thread only copies frames out of it, so it never waits on the network or
// on the decoder.
//
// When a stalled server leaves the buffer dry, the track plays silence until the buffer holds 250
// ms of audio again and then fades back in over 10 ms.
//
// The track starts without a fade and ends on its last frame, so it plays gaplessly on from the
// track before it and into the next. It never seeks in place, since its decoder reads a stream that
// cannot.
type Buffered struct {
	// frameBuffer holds the decoded frames and plays them to the audio thread.
	*frameBuffer

	// stop ends the decoder's read from another goroutine, for Close.
	stop io.Closer
	// cancel stops the decode goroutine.
	cancel context.CancelFunc
	// finished is closed when the decode goroutine returns.
	finished chan struct{}
	// closeOnce makes Close safe to call twice.
	closeOnce sync.Once
	// frames is the track's length in frames, or 0 when unknown.
	frames int
}

var _ beep.StreamSeekCloser = (*Buffered)(nil)

// NewBuffered starts decoding a remote track ahead of the audio thread. It waits until the buffer
// holds 250 ms of audio, or the track ended first. The track's first frames then play at once.
//
// Parameters:
//   - ctx: ends the wait, and bounds the decoding for as long as the track plays.
//   - feed: the track's decoder and what stops its reads.
//
// Returns:
//   - *Decoded: the track, in the decoder's format and with its length, which cannot seek. The
//     caller closes it.
//   - error: ctx's error when it ended before the buffer filled, after the track is closed.
func NewBuffered(ctx context.Context, feed Feed) (*Decoded, error) {
	decodeCtx, cancel := context.WithCancel(ctx)

	buffered := &Buffered{
		frameBuffer: newFrameBuffer(feed.Decoded.Format), stop: feed.Stop, cancel: cancel,
		finished: make(chan struct{}), closeOnce: sync.Once{}, frames: feed.Decoded.Frames,
	}

	// The track starts as it is, without a fade, so a gapless join into it stays seamless.
	buffered.playing, buffered.faded = true, buffered.fade

	go buffered.run(decodeCtx, feed.Decoded.Stream)

	select {
	case <-buffered.filled:
	case <-ctx.Done():
		_ = buffered.Close()

		return nil, fmt.Errorf("decode ahead: %w", ctx.Err())
	}

	return &Decoded{
		Stream: buffered, Live: feed.Decoded.Live, Format: feed.Decoded.Format, Frames: feed.Decoded.Frames,
		Seekable: false, Damaged: feed.Decoded.Damaged, Revision: feed.Decoded.Revision,
	}, nil
}

// Close stops the decode goroutine and ends the read it waits on, and waits for the goroutine to
// close the decoder and finish. Call it only once no Stream call is in flight.
//
// Returns:
//   - error: always nil. A failure closing a remote stream leaves nothing to recover.
func (b *Buffered) Close() error {
	b.closeOnce.Do(func() {
		b.cancel()

		if b.stop != nil {
			_ = b.stop.Close()
		}

		<-b.finished
	})

	return nil
}

// Len returns the track's length.
//
// Returns:
//   - int: the length in frames, or 0 when unknown.
func (b *Buffered) Len() int {
	return b.frames
}

// Position returns how far the track has played, leaving out the silence of a stall.
//
// Returns:
//   - int: the frames played.
func (b *Buffered) Position() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.played
}

// Seek refuses, because the track's stream cannot seek in place and its source opens it again at
// the position instead.
//
// Returns:
//   - error: [audio.ErrNotSeekable].
func (*Buffered) Seek(int) error {
	return audio.ErrNotSeekable
}

// run decodes the track into the buffer until it ends or ctx ends and then closes the decoder, off
// the audio thread. A decoder that panics ends the track rather than gofi.
//
// Parameters:
//   - ctx: ends the decoding.
//   - stream: the decoder.
func (b *Buffered) run(ctx context.Context, stream beep.StreamCloser) {
	defer close(b.finished)

	defer func() {
		cause := recover()
		if cause != nil {
			b.end(fmt.Errorf("%w: %v", errDecoderPanic, cause))
		}

		_ = stream.Close()
	}()

	b.decode(ctx, stream, make([][2]float64, 0, chunkFrames)[:chunkFrames])
	b.end(stream.Err())
}
