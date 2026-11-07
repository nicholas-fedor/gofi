// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import "time"

// Swap replaces old with track, which plays from offset. The track old must be the current track.
// The queued next track stays queued, and old is reported by [Engine.TakeFinished]. A remote
// track seeks this way. The caller opens track at offset and fills its read-ahead before Swap, so
// the swap itself never waits. Call Swap inside [Sink.Flush].
//
// Parameters:
//   - old: the track being replaced.
//   - track: the replacement, already at offset.
//   - offset: where track starts within the entry it plays.
//
// Returns:
//   - error: [ErrNotCurrent] when old is no longer the current track.
func (e *Engine) Swap(old, track *Track, offset time.Duration) error {
	e.prepare(track)

	e.mu.Lock()
	defer e.mu.Unlock()

	if old == nil || old != e.cur {
		return ErrNotCurrent
	}

	e.finished = append(e.finished, Finished{Track: old, Err: nil})
	e.cur = track
	e.segments = []segment{{track: track, start: e.cursorLocked(), offset: offset, rate: track.rate}}
	e.wantLocked()

	return nil
}
