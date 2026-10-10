// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gopxl/beep/v2"
)

// Track is an open track handed to the [Engine]. Its identity is the pointer.
type Track struct {
	dec      *Decoded
	streamer beep.Streamer
	// level is the gain stage the track's frames pass through. The engine lock guards it once
	// the track is handed to the engine.
	level level
}

// Finished reports a track that the engine stopped decoding.
type Finished struct {
	// Track is the finished track. The receiver must close it.
	Track *Track
	// Err is the decode error that ended the track early, if any.
	Err error
}

// Position is the playback position at the device output.
type Position struct {
	// Track is the track being heard, or nil when nothing is playing.
	Track *Track
	// Elapsed is the position within Track.
	Elapsed time.Duration
}

// segment marks the output frame at which a track starts being heard.
type segment struct {
	track  *Track
	start  int64
	offset time.Duration
}

// Engine is the [FrameSource] that plays a current track and an optional next track gaplessly.
//
// Stream runs on the sink's read goroutine. Every other method is called by the playback
// controller. Load and Seek must run inside [Sink.Flush] so that discarded audio and the
// position bookkeeping stay in step.
type Engine struct {
	events   chan struct{}
	cur      *Track
	next     *Track
	finished []Finished
	segments []segment
	written  int64
	pending  int64
	rate     int
	mu       sync.Mutex
}

const (
	// chunkFrames bounds how many frames are produced per lock hold on the audio goroutine.
	chunkFrames = 1024
	// resampleQuality is the beep resampler quality (interpolation points per side).
	resampleQuality = 4
)

var (
	// ErrNotSeekable is returned by [Engine.Seek] for a track that cannot seek.
	ErrNotSeekable = errors.New("track is not seekable")
	// ErrNotCurrent is returned by [Engine.Seek] when the track is no longer the one being
	// decoded, because it finished while the seek was in flight.
	ErrNotCurrent = errors.New("track is not current")
)

var _ FrameSource = (*Engine)(nil)

// NewTrack wraps an open decoder for the engine.
//
// Parameters:
//   - dec: the decoder.
//   - gain: the factor every sample is multiplied by, such as the track's ReplayGain, where 1
//     leaves the samples as they are. [Engine.SetGain] changes it later.
//
// Returns:
//   - *Track: the track, which plays at gain from its first frame.
func NewTrack(dec *Decoded, gain float64) *Track {
	return &Track{dec: dec, streamer: nil, level: level{gain: gain, target: gain, step: 0, left: 0}}
}

// Close closes the track's decoder and its source.
func (t *Track) Close() error {
	err := t.dec.Stream.Close()
	if err != nil {
		return fmt.Errorf("close track: %w", err)
	}

	return nil
}

// Decoded returns the track's decoder.
func (t *Track) Decoded() *Decoded {
	return t.dec
}

// NewEngine returns an idle engine producing frames at rate.
func NewEngine(rate int) *Engine {
	return &Engine{
		events:   make(chan struct{}, 1),
		cur:      nil,
		next:     nil,
		finished: nil,
		segments: nil,
		written:  0,
		pending:  0,
		rate:     rate,
		mu:       sync.Mutex{},
	}
}

// Enqueue sets track to play gaplessly after the current track, or immediately when nothing is
// playing. A previously queued next track is replaced and reported by [Engine.TakeFinished]. A
// nil track only drops the queued next track.
func (e *Engine) Enqueue(track *Track) {
	if track != nil {
		e.prepare(track)
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if e.next != nil {
		e.finished = append(e.finished, Finished{Track: e.next, Err: nil})
		e.next = nil
	}

	switch {
	case track == nil:
	case e.cur == nil:
		e.cur = track
		e.segments = append(e.segments, segment{track: track, start: e.cursorLocked(), offset: 0})
	default:
		e.next = track
	}
}

// Events returns a channel that receives a value whenever tracks finish decoding. Call
// [Engine.TakeFinished] and [Engine.Tracks] after each event.
func (e *Engine) Events() <-chan struct{} {
	return e.events
}

// Load replaces everything with t, which plays from offset. A nil t stops playback. Replaced
// tracks are reported by [Engine.TakeFinished]. Call Load inside [Sink.Flush].
//
// The caller seeks t to offset before Load, so slow seeks happen outside the flush.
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

	e.cur, e.next = track, nil
	e.segments = []segment{{track: track, start: e.cursorLocked(), offset: offset}}
}

// Position returns what is being heard, given the frames still buffered in the sink.
func (e *Engine) Position(buffered int) Position {
	e.mu.Lock()
	defer e.mu.Unlock()

	if len(e.segments) == 0 {
		return Position{}
	}

	played := max(e.written-int64(buffered), 0)

	idx := 0

	for i, seg := range e.segments {
		if seg.start <= played {
			idx = i
		}
	}

	// Segments before the one being heard are no longer needed.
	e.segments = e.segments[idx:]

	seg := e.segments[0]

	if seg.track == nil {
		return Position{}
	}

	// The sink can briefly report more buffered frames than were played since the segment
	// started, so elapsed never goes below the segment offset.
	heard := max(played-seg.start, 0)
	elapsed := seg.offset + time.Duration(heard)*time.Second/time.Duration(e.rate)

	return Position{Track: seg.track, Elapsed: elapsed}
}

// Seek moves t, which must be the current track, to pos. Call Seek inside [Sink.Flush].
func (e *Engine) Seek(track *Track, pos time.Duration) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if track == nil || track != e.cur {
		return ErrNotCurrent
	}

	if !track.dec.Seekable {
		return ErrNotSeekable
	}

	frame := min(max(track.dec.Format.SampleRate.N(pos), 0), track.dec.Frames)

	err := track.dec.Stream.Seek(frame)
	if err != nil {
		return fmt.Errorf("seek: %w", err)
	}

	e.prepare(track)

	e.segments = []segment{
		{track: track, start: e.cursorLocked(), offset: track.dec.Format.SampleRate.D(frame)},
	}

	return nil
}

// Stream fills dst with audio from the current track, then the next one, then silence.
//
// Frames count as written only when Stream returns, because the sink adds them to its buffer
// after the call. Counting them earlier would let [Engine.Position] run ahead of the sink.
func (e *Engine) Stream(dst [][2]float64) {
	for len(dst) > 0 {
		chunk := dst[:min(len(dst), chunkFrames)]

		e.mu.Lock()
		e.fillLocked(chunk)
		e.mu.Unlock()

		dst = dst[len(chunk):]
	}

	e.mu.Lock()

	e.written += e.pending

	e.pending = 0
	e.mu.Unlock()
}

// TakeFinished returns and forgets the tracks that stopped decoding, in order.
func (e *Engine) TakeFinished() []Finished {
	e.mu.Lock()
	defer e.mu.Unlock()

	done := e.finished

	e.finished = nil

	return done
}

// Tracks returns the track being decoded and the track queued after it. Either may be nil.
//
//nolint:nonamedreturns // Same-type returns need names.
func (e *Engine) Tracks() (cur, next *Track) {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.cur, e.next
}

// advanceLocked retires the current track and starts the next one at output frame at.
func (e *Engine) advanceLocked(at int64) {
	e.finished = append(e.finished, Finished{Track: e.cur, Err: e.cur.dec.Stream.Err()})
	e.cur, e.next = e.next, nil
	e.segments = append(e.segments, segment{track: e.cur, start: at, offset: 0})

	select {
	case e.events <- struct{}{}:
	default:
	}
}

// cursorLocked returns the output frame that the next produced frame will occupy.
func (e *Engine) cursorLocked() int64 {
	return e.written + e.pending
}

// fillLocked fills chunk and advances the write cursor. Each track's frames get that track's
// gain, so a gapless change of track changes the gain on the exact frame.
func (e *Engine) fillLocked(chunk [][2]float64) {
	filled := 0

	for filled < len(chunk) && e.cur != nil {
		streamed, ok := e.cur.streamer.Stream(chunk[filled:])

		e.cur.level.apply(chunk[filled : filled+streamed])

		filled += streamed

		// A streamer that makes no progress is treated as finished, so a broken decoder
		// cannot spin the audio goroutine.
		if !ok || streamed == 0 {
			e.advanceLocked(e.cursorLocked() + int64(filled))
		}
	}

	clear(chunk[filled:])

	e.pending += int64(len(chunk))
}

// prepare builds the streamer for t, resampling when its rate differs from the output.
func (e *Engine) prepare(track *Track) {
	from := track.dec.Format.SampleRate
	if int(from) == e.rate {
		track.streamer = track.dec.Stream

		return
	}

	track.streamer = beep.Resample(resampleQuality, from, beep.SampleRate(e.rate), track.dec.Stream)
}
