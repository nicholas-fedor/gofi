// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/audio/resample"
)

// Track is an open track handed to the [Engine]. Its identity is the pointer.
type Track struct {
	dec      *decode.Decoded
	streamer beep.Streamer
	// level is the gain stage the track's frames pass through. The engine lock guards it once
	// the track is handed to the engine.
	level level
	// rate is the rate the track plays at, its own or the output's. The engine lock guards it
	// once the track is handed to the engine.
	rate int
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

// segment marks the output frame at which a track starts being heard, and the rate its frames
// play at.
type segment struct {
	track  *Track
	start  int64
	offset time.Duration
	rate   int
}

// Engine is the [FrameSource] that plays a current track and an optional next track gaplessly.
// An engine that follows the tracks' rates plays each track at its own rate. It asks the sink to
// switch the output's rate between tracks, as [RateFollower] describes.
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
	// nextOffset is where next starts within the entry it plays.
	nextOffset time.Duration
	// rate is the output's rate.
	rate int
	// held is the most frames the sink has said it holds, which [Engine.Position] keeps the
	// segments of.
	held int
	// want is the rate the output must switch to before the current track plays, or 0.
	want int
	mu   sync.Mutex
	// follow reports whether each track plays at its own rate.
	follow bool
}

// chunkFrames bounds how many frames the audio goroutine decodes between its updates of the
// engine's position bookkeeping.
const chunkFrames = 1024

// ErrNotCurrent is returned by [Engine.Seek] when the track is no longer the one being
// decoded, because it finished while the seek was in flight.
var ErrNotCurrent = errors.New("track is not current")

var _ output.FrameSource = (*Engine)(nil)

// NewTrack wraps an open decoder for the engine.
//
// Parameters:
//   - dec: the decoder.
//   - gain: the factor every sample is multiplied by, such as the track's ReplayGain. A gain of
//     1 leaves the samples as they are. [Engine.SetGain] changes it later.
//
// Returns:
//   - *Track: the track, which plays at gain from its first frame.
func NewTrack(dec *decode.Decoded, gain float64) *Track {
	return &Track{dec: dec, streamer: nil, level: level{gain: gain, target: gain, step: 0, left: 0}, rate: 0}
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
func (t *Track) Decoded() *decode.Decoded {
	return t.dec
}

// NewEngine returns an idle engine producing frames at rate.
func NewEngine(rate int) *Engine {
	return &Engine{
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

	e.cur, e.next, e.nextOffset = track, nil, 0
	e.segments = []segment{{track: track, start: e.cursorLocked(), offset: offset, rate: rateOf(track)}}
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

	// The sink can briefly report more buffered frames than were played since the segment
	// started, so elapsed never goes below the segment offset.
	heard, _ := audio.FrameTime(max(played-seg.start, 0), seg.rate)

	return Position{Track: seg.track, Elapsed: seg.offset + heard}
}

// Seek moves t to pos. The track t must be the current track. Call Seek inside [Sink.Flush].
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

	e.segments = []segment{{track: track, start: e.cursorLocked(), offset: offset, rate: track.rate}}

	return nil
}

// Stream fills dst with audio from the current track, then the next one, then silence.
//
// Frames count as written only when Stream returns, because the sink adds them to its buffer
// after the call. Counting them earlier would let [Engine.Position] run ahead of the sink.
func (e *Engine) Stream(dst [][2]float64) {
	for len(dst) > 0 {
		chunk := dst[:min(len(dst), chunkFrames)]

		e.fill(chunk)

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
	e.finished = append(e.finished, Finished{Track: e.cur, Err: e.cur.streamer.Err()})
	e.segments = append(e.segments, segment{track: e.next, start: at, offset: e.nextOffset, rate: rateOf(e.next)})
	e.cur, e.next, e.nextOffset = e.next, nil, 0
	e.wantLocked()

	select {
	case e.events <- struct{}{}:
	default:
	}
}

// cursorLocked returns the output frame that the next produced frame will occupy.
func (e *Engine) cursorLocked() int64 {
	return e.written + e.pending
}

// fill fills chunk and advances the write cursor. Each track's frames get that track's gain, so
// a gapless change of track changes the gain on the exact frame. While the output must switch
// rates first, the rest of the chunk is silence.
//
// The decoder streams outside the engine lock, so a remote track whose decoder waits on the
// network holds up only the audio, never the controller's calls into the engine. Load and Seek
// change the current track and its decoder. They run inside [Sink.Flush], which never runs while
// the sink streams. So the track cannot change while it decodes.
func (e *Engine) fill(chunk [][2]float64) {
	filled := 0

	for filled < len(chunk) {
		e.mu.Lock()

		cur := e.cur
		ready := cur != nil && e.want == 0
		e.mu.Unlock()

		if !ready {
			break
		}

		streamed, ok := cur.streamer.Stream(chunk[filled:])

		e.mu.Lock()

		cur.level.apply(chunk[filled : filled+streamed])

		filled += streamed

		// A streamer that makes no progress is treated as finished, so a broken decoder
		// cannot spin the audio goroutine.
		if !ok || streamed == 0 {
			e.advanceLocked(e.cursorLocked() + int64(filled))
		}

		e.mu.Unlock()
	}

	clear(chunk[filled:])

	e.mu.Lock()

	e.pending += int64(len(chunk))
	e.mu.Unlock()
}

// prepare builds the streamer for t. The track plays at its own rate when the engine follows the
// tracks' rates and the output can play that rate. Otherwise it plays resampled to the output's
// rate. An engine that follows the rates never reads its own rate here, because that rate changes
// on the sink's goroutine.
func (e *Engine) prepare(track *Track) {
	native := int(track.dec.Format.SampleRate)

	switch {
	case !e.follow:
		track.rate = e.rate
	case output.Playable(native):
		track.rate = native
	default:
		track.rate = output.DefaultSampleRate
	}

	resampleTrack(track)
}

// resampleTrack builds the streamer of a track at the rate it plays at, resampling its decoder
// when the decoder's rate differs. The decoder streams guarded, so a decoder that panics ends
// its track.
//
// Parameters:
//   - track: the track, whose rate is set.
func resampleTrack(track *Track) {
	from := track.dec.Format.SampleRate
	decoder := decode.Guard(track.dec.Stream)

	if int(from) == track.rate {
		track.streamer = decoder

		return
	}

	track.streamer = resample.New(from, beep.SampleRate(track.rate), decoder)
}

// Reconnecting reports whether the track is a live stream whose connection ended and which is
// being redialed while it plays silence.
//
// Returns:
//   - bool: true while the track's stream redials.
func (t *Track) Reconnecting() bool {
	live, ok := t.dec.Stream.(*decode.Live)

	return ok && live.Reconnecting()
}

// pruneLocked drops the segments the sink can no longer be playing. Those are the segments before
// the last one that started at least as long ago as the most frames the sink has said it holds. A
// count read before the sink pulled more frames may put a boundary behind what is heard for one
// call. So the segments are kept until no count could reach them. Call it with mu held.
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
