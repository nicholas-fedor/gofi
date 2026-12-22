// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/eq"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
)

// Finished reports a track that the engine stopped decoding.
type Finished struct {
	// Track is the finished track, which the receiver must close.
	Track *Track
	// Err is the decode error that ended the track, if any.
	Err error
}

// Position is the playback position at the device output.
type Position struct {
	// Track is the track being heard, or nil when nothing is playing.
	Track *Track
	// Elapsed is the position within Track.
	Elapsed time.Duration
}

// segment marks the output frame at which a track starts being heard, and the rate its frames play
// at.
type segment struct {
	// track is the track heard, or nil for silence after the last track.
	track *Track
	// start is the output frame the segment starts at.
	start int64
	// offset is where in the track the segment starts.
	offset time.Duration
	// rate is the rate the track's frames play at.
	rate int
	// still reports whether the segment is of silent frames that a stalled track played.
	// Throughout such a segment, the track's position is the segment's offset.
	still bool
}

// Engine is the [output.FrameSource] that plays a current track and an optional next track gaplessly.
// An engine that follows the tracks' rates plays each track at its own rate. It asks the sink to
// switch the output's rate between tracks, as [output.RateFollower] describes.
//
// Stream runs on the sink's read goroutine. Every other method is called by the playback
// controller. Load and Seek must run inside [output.Sink.Flush] so that discarded audio and the
// position bookkeeping stay in step.
type Engine struct {
	// curve is the equalizer's curve, or nil while the equalizer is off. [Engine.SetCurve] swaps
	// it, and the audio goroutine reads it once a chunk.
	curve    atomic.Pointer[eq.Curve]
	events   chan struct{}
	cur      *Track
	next     *Track
	finished []Finished
	segments []segment
	// equalizer filters the frames through the curve, on the audio goroutine alone.
	equalizer eq.Filter
	written   int64
	pending   int64
	// nextOffset is where next starts within the entry it plays.
	nextOffset time.Duration
	// rate is the output's rate.
	rate int
	// held is the most frames the sink has said it holds, which [Engine.Position] keeps the
	// segments.
	held int
	// want is the rate the output must switch to before the current track plays, or 0.
	want int
	mu   sync.Mutex
	// follow reports whether each track plays at its own rate, for a sink that switches the
	// output's rate between tracks.
	//
	// A track at a rate outside 8 kHz to 384 kHz then plays resampled to
	// [output.DefaultSampleRate]. Tracks at one rate play gaplessly, and the output switches before
	// a track at another rate.
	follow bool
}

// ErrNotCurrent is returned by [Engine.Seek] when the track is no longer the one being decoded,
// because it finished while the seek was in flight.
var ErrNotCurrent = errors.New("track is not current")

var _ output.FrameSource = (*Engine)(nil)

// newEngine returns an idle engine producing frames at rate, which plays every track at that rate
// until [Open] has it follow the tracks' rates.
func newEngine(rate int) *Engine {
	return &Engine{
		curve:      atomic.Pointer[eq.Curve]{},
		equalizer:  eq.Filter{},
		events:     make(chan struct{}, 1),
		cur:        nil,
		next:       nil,
		finished:   nil,
		segments:   nil,
		written:    0,
		pending:    0,
		nextOffset: 0,
		rate:       rate,
		want:       0,
		held:       0,
		mu:         sync.Mutex{},
		follow:     false,
	}
}

// Events returns a channel that receives a value whenever tracks finish decoding. Call
// [Engine.TakeFinished] and [Engine.Tracks] after each event.
func (e *Engine) Events() <-chan struct{} {
	return e.events
}

// Load replaces everything with a track, which plays from an offset, or stops playback for nil.
// Replaced tracks are reported by [Engine.TakeFinished]. Call Load inside [output.Sink.Flush].
//
// The caller seeks the track to the offset before Load, so slow seeks happen outside the flush.
func (e *Engine) Load(track *Track, offset time.Duration) {
	if track != nil {
		e.prepare(track)
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	for _, old := range []*Track{e.cur, e.next} {
		if old != nil {
			e.finished = append(e.finished, Finished{Track: old, Err: nil})
		}
	}

	e.cur, e.next, e.nextOffset = track, nil, 0
	e.segments = []segment{{track: track, start: e.cursorLocked(), offset: offset, rate: rateOf(track), still: false}}
	e.wantLocked()
}

// Position returns what is being heard, given the frames still buffered in the sink.
func (e *Engine) Position(buffered int) Position {
	e.mu.Lock()
	defer e.mu.Unlock()

	if len(e.segments) == 0 {
		return Position{}
	}

	e.held = max(e.held, buffered)
	e.pruneLocked()

	played := max(e.written-int64(buffered), 0)

	idx := 0

	for i, seg := range e.segments {
		if seg.start <= played {
			idx = i
		}
	}

	seg := e.segments[idx]

	if seg.track == nil {
		return Position{}
	}

	return Position{Track: seg.track, Elapsed: seg.elapsed(played)}
}

// Seek moves t, the current track, to pos. Call it inside [output.Sink.Flush].
func (e *Engine) Seek(track *Track, pos time.Duration) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if track == nil || track != e.cur {
		return ErrNotCurrent
	}

	if !track.dec.Seekable {
		return audio.ErrNotSeekable
	}

	frame := min(audio.FrameCount(pos, int(track.dec.Format.SampleRate)), track.dec.Frames)

	err := decode.SeekGuarded(track.dec.Stream, frame)
	if err != nil {
		return fmt.Errorf("seek: %w", err)
	}

	e.prepare(track)

	offset, _ := audio.FrameTime(int64(frame), int(track.dec.Format.SampleRate))

	e.segments = []segment{{track: track, start: e.cursorLocked(), offset: offset, rate: track.rate, still: false}}

	return nil
}

// TakeFinished returns and forgets the tracks that stopped decoding, in order.
func (e *Engine) TakeFinished() []Finished {
	e.mu.Lock()
	defer e.mu.Unlock()

	done := e.finished

	e.finished = nil

	return done
}

// Tracks returns the track being decoded and the track queued after it, either of which may be nil.
//
//nolint:nonamedreturns // Same-type returns need names.
func (e *Engine) Tracks() (cur, next *Track) {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.cur, e.next
}

// cursorLocked returns the output frame that the next produced frame will occupy.
func (e *Engine) cursorLocked() int64 {
	return e.written + e.pending
}

// pruneLocked drops the segments the sink can no longer be playing.
//
// Those are the segments before the last one that started at least as long ago as the most frames
// the sink has said it holds. A count read before the sink pulled more frames may put a boundary
// behind what is heard for one call. A segment is dropped only once the frame being heard is past
// it for any count the sink may report.
//
// Call it with mu held.
func (e *Engine) pruneLocked() {
	heard := e.written - int64(e.held)
	keep := 0

	for i := 1; i < len(e.segments); i++ {
		if e.segments[i].start <= heard {
			keep = i
		}
	}

	e.segments = e.segments[keep:]
}
