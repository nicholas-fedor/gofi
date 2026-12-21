// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// stallLocked holds the position of the current track over the silent frames the track played while
// its server stalled.
//
// The position then shows where the track's audio stopped rather than running on, and a stall that
// goes on from the last one extends it. Call it with mu held.
//
// Parameters:
//   - track: the current track.
//   - at: the output frame the silence starts at.
//   - frames: how many output frames of silence played.
func (e *Engine) stallLocked(track *Track, at int64, frames int) {
	last := len(e.segments) - 1
	if last < 0 || e.segments[last].track != track {
		return
	}

	end := at + int64(frames)

	if last > 0 && e.segments[last-1].still && e.segments[last-1].track == track && e.segments[last].start == at {
		e.segments[last].start = end

		return
	}

	seg := e.segments[last]
	held := seg.elapsed(at)

	e.segments = append(e.segments,
		segment{track: track, start: at, offset: held, rate: seg.rate, still: true},
		segment{track: track, start: end, offset: held, rate: seg.rate, still: false},
	)
}

// elapsed returns where in its track the segment is at an output frame.
//
// Parameters:
//   - frame: the output frame, at or after the segment's start.
//
// Returns:
//   - [time.Duration]: the position in the track, which holds at the segment's offset over a stall.
func (s segment) elapsed(frame int64) time.Duration {
	if s.still {
		return s.offset
	}

	// The sink can briefly report more buffered frames than were played since the segment started,
	// so elapsed never goes below the segment offset.
	heard, _ := audio.FrameTime(max(frame-s.start, 0), s.rate)

	return s.offset + heard
}
