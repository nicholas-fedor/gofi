// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"github.com/nicholas-fedor/gofi/internal/audio/output"
)

// chunkFrames bounds how many frames the audio goroutine decodes between its updates of the
// engine's position bookkeeping.
const chunkFrames = 1024

// Stream fills a slice of frames with audio from the current track, then the next one, then
// silence.
//
// Frames count as written only when Stream returns, because the sink adds them to its buffer after
// the call. Counting them earlier would let [Engine.Position] run ahead of the sink.
//
// Parameters:
//   - dst: the frames to fill, every one of them.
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

// advanceLocked retires the current track and starts the next one at output frame at.
//
// Parameters:
//   - at: the output frame the next track starts on.
func (e *Engine) advanceLocked(at int64) {
	e.finished = append(e.finished, Finished{Track: e.cur, Err: e.cur.streamer.Err()})
	e.segments = append(e.segments, segment{
		track: e.next, start: at, offset: e.nextOffset, rate: rateOf(e.next), still: false,
	})
	e.cur, e.next, e.nextOffset = e.next, nil, 0
	e.wantLocked()

	select {
	case e.events <- struct{}{}:
	default:
	}
}

// fill fills chunk and advances the write cursor.
//
// Each track's frames get that track's gain, so a gapless change of track changes the gain on the
// exact frame. The equalizer then filters them at the track's rate.
//
// While the output must switch rates first, the rest of the chunk is silence. A remote track plays
// silent frames while its server stalls, and the track's position does not advance over them.
//
// The decoder streams outside the engine lock. A slow decoder then holds up only the audio, and the
// controller's calls into the engine still return. Since a remote track decodes ahead on a
// goroutine of its own, its decoder never waits on the network here.
//
// Load and Seek change the current track and its decoder, and they run inside [output.Sink.Flush].
// Since a flush never runs while the sink streams, the track cannot change while it decodes. The
// equalizer filters outside the lock too, since it reads its curve atomically.
//
// Parameters:
//   - chunk: the frames to fill, at most as many as the engine produces at once.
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

		before := cur.silenced()
		start := filled
		streamed, ok := cur.streamer.Stream(chunk[filled:])

		e.mu.Lock()

		cur.level.apply(chunk[filled : filled+streamed])

		stalled := min(cur.stalled(before), streamed)
		if stalled > 0 {
			e.stallLocked(cur, e.cursorLocked()+int64(filled+streamed-stalled), stalled)
		}

		filled += streamed

		// A streamer that makes no progress is treated as finished, so a broken decoder cannot spin
		// the audio goroutine.
		if !ok || streamed == 0 {
			e.advanceLocked(e.cursorLocked() + int64(filled))
		}

		e.mu.Unlock()

		e.equalizer.Apply(chunk[start:filled], e.curve.Load(), cur.rate)
	}

	clear(chunk[filled:])

	e.mu.Lock()

	e.pending += int64(len(chunk))
	e.mu.Unlock()
}

// prepare builds the streamer for t.
//
// The track plays at its own rate when the engine follows the tracks' rates and the output can play
// that rate. Otherwise it plays resampled to the output's rate. An engine that follows the rates
// never reads its own rate here, because that rate changes on the sink's goroutine.
//
// Parameters:
//   - track: the track, whose rate and streamer are set.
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
