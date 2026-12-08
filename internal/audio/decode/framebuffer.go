// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// frameBuffer holds the frames a decode goroutine decoded ahead of the audio thread, in a ring
// that holds 1 second of audio. The audio thread only copies frames out of it, so it never waits
// on the network or on a decoder. It plays silence until the buffer holds 250 ms of audio, at the
// start and again whenever it runs dry, so a stream that arrives in small pieces never plays as
// fragments broken by silence. Each time the audio starts, it fades in over 10 ms. Once the
// stream has ended, the buffer plays out its last frames and ends.
type frameBuffer struct {
	// err is the failure that ended the stream, or nil.
	err error
	// space wakes the decode goroutine after the audio thread has taken frames out of the ring.
	// The channel buffers one wake-up.
	space chan struct{}
	// filled is closed once the buffer first holds enough to play, or the stream ended first.
	filled chan struct{}
	// ring holds the decoded frames not yet played, oldest at head.
	ring [][2]float64
	// silenced counts the frames of silence played in place of frames not yet decoded.
	silenced atomic.Int64
	// mu guards err, ring, head, size, faded, played, playing, ended and announced.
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
	// played counts the decoded frames played.
	played int
	// draining reports whether no frames are coming soon, such as while a live stream redials.
	// The frames held then play without waiting for the buffer to fill.
	draining atomic.Bool
	// playing reports whether the stream plays its buffered frames, rather than silence while
	// the buffer fills.
	playing bool
	// ended reports that the stream ended, so ring holds its last frames.
	ended bool
	// announced reports whether filled is closed.
	announced bool
}

// Buffering of a stream decoded ahead.
const (
	// aheadBuffer is how much decoded audio the buffer holds ahead of the audio thread.
	aheadBuffer = time.Second
	// aheadFill is how much audio the buffer holds before it plays, which outlasts the gaps
	// between the pieces a server delivers.
	aheadFill = 250 * time.Millisecond
	// aheadFade is how long the audio fades in each time it starts, so it never starts partway
	// through a waveform at full level.
	aheadFade = 10 * time.Millisecond
)

// newFrameBuffer returns an empty buffer for a stream at a rate.
//
// Parameters:
//   - format: the stream's format.
//
// Returns:
//   - *frameBuffer: the buffer, which plays silence until it fills.
func newFrameBuffer(format beep.Format) *frameBuffer {
	rate := int(format.SampleRate)
	frames := max(audio.FrameCount(aheadBuffer, rate), chunkFrames)

	return &frameBuffer{
		err: nil, space: make(chan struct{}, 1), filled: make(chan struct{}), ring: make([][2]float64, frames),
		silenced: atomic.Int64{}, mu: sync.Mutex{}, head: 0, size: 0,
		fill: min(audio.FrameCount(aheadFill, rate), frames), fade: max(audio.FrameCount(aheadFade, rate), 1),
		faded: 0, played: 0, draining: atomic.Bool{}, playing: false, ended: false, announced: false,
	}
}

// Err returns the failure that ended the stream.
//
// Returns:
//   - error: the failure that ended the stream, or nil while it plays or after a clean end.
func (b *frameBuffer) Err() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.err
}

// Silenced returns how many silent frames the stream played in place of frames not yet decoded,
// such as while a stalled server sends nothing. The count only grows.
//
// Returns:
//   - int64: the frames of silence, at the stream's rate.
func (b *frameBuffer) Silenced() int64 {
	return b.silenced.Load()
}

// Stream fills samples from the buffer without waiting, since the audio thread calls it. It
// writes silence for what the buffer lacks, and while the buffer fills. It copies at most 1,024
// frames per lock hold.
//
// Parameters:
//   - samples: where the frames go.
//
// Returns:
//   - int: how many frames were written, which is the whole slice until the stream ends.
//   - bool: false once the stream ended and its last frames have played.
func (b *frameBuffer) Stream(samples [][2]float64) (int, bool) {
	filled := 0
	ended := false

	for filled < len(samples) {
		b.mu.Lock()

		taken := b.takeLocked(samples[filled:min(len(samples), filled+chunkFrames)])

		ended = b.ended && b.size == 0

		b.mu.Unlock()

		filled += taken

		if taken == 0 {
			break
		}
	}

	if filled > 0 {
		select {
		case b.space <- struct{}{}:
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
		b.silenced.Add(int64(len(samples) - filled))

		return len(samples), true
	}
}

// announceLocked closes filled, once.
func (b *frameBuffer) announceLocked() {
	if !b.announced {
		b.announced = true

		close(b.filled)
	}
}

// decode decodes stream into the buffer until the stream ends or ctx ends.
//
// Parameters:
//   - ctx: ends the decoding.
//   - stream: the frames, at the buffer's rate.
//   - scratch: where each chunk is decoded before it goes into the buffer.
func (b *frameBuffer) decode(ctx context.Context, stream beep.Streamer, scratch [][2]float64) {
	for {
		room := b.room(ctx)
		if room == 0 {
			return
		}

		read, ok := stream.Stream(scratch[:min(room, len(scratch))])

		b.push(scratch[:read])

		// A decoder that makes no progress has ended, so a broken one cannot spin.
		if !ok || read == 0 {
			return
		}
	}
}

// end ends the stream with err once the buffer has played out.
//
// Parameters:
//   - err: why the stream ended, or nil for its end.
func (b *frameBuffer) end(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.err, b.ended = err, true
	b.announceLocked()
}

// push appends frames to the buffer. The caller made room for them.
//
// Parameters:
//   - frames: the decoded frames.
func (b *frameBuffer) push(frames [][2]float64) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, frame := range frames {
		b.ring[(b.head+b.size)%len(b.ring)] = frame
		b.size++
	}

	if b.size >= b.fill {
		b.announceLocked()
	}
}

// room waits until the buffer has room, and returns how many frames fit.
//
// Parameters:
//   - ctx: ends the wait.
//
// Returns:
//   - int: the room in frames, or 0 when ctx ended first.
func (b *frameBuffer) room(ctx context.Context) int {
	for {
		b.mu.Lock()

		free := len(b.ring) - b.size
		b.mu.Unlock()

		if ctx.Err() != nil {
			return 0
		}

		if free > 0 {
			return free
		}

		select {
		case <-b.space:
		case <-ctx.Done():
			return 0
		}
	}
}

// takeLocked moves the oldest frames of the buffer into the caller's slice, once the stream
// plays them. The stream starts playing once the buffer holds enough to play on without a gap,
// or once no more is coming soon. It stops when the buffer runs dry, so it fills again before
// the next frames play. The first frames after each start fade in.
//
// Parameters:
//   - dst: where the frames go.
//
// Returns:
//   - int: how many frames were moved.
func (b *frameBuffer) takeLocked(dst [][2]float64) int {
	if !b.playing && (b.size >= b.fill || b.ended || b.draining.Load()) {
		b.playing, b.faded = true, 0
	}

	if !b.playing {
		return 0
	}

	taken := min(len(dst), b.size)

	for i := range taken {
		frame := b.ring[(b.head+i)%len(b.ring)]

		if b.faded < b.fade {
			b.faded++

			gain := float64(b.faded) / float64(b.fade)

			frame = [2]float64{frame[0] * gain, frame[1] * gain}
		}

		dst[i] = frame
	}

	b.head = (b.head + taken) % len(b.ring)

	b.size -= taken

	b.played += taken

	if taken < len(dst) {
		b.playing = false
	}

	return taken
}
