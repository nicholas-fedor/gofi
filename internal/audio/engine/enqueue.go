// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import "time"

// Enqueue sets track to play gaplessly from its start after the current track. When nothing is
// playing, track plays immediately, as [Engine.EnqueueAt] does.
//
// Parameters:
//   - track: the track, or nil to drop only the queued next track.
func (e *Engine) Enqueue(track *Track) {
	e.EnqueueAt(track, 0)
}

// EnqueueAt sets track to play gaplessly after the current track, or immediately when nothing is
// playing. A next track queued earlier is replaced and reported by [Engine.TakeFinished]. A
// nil track only drops the queued next track.
//
// Parameters:
//   - track: the track, already at offset, or nil.
//   - offset: where track starts within the entry it plays, such as where an episode resumes.
func (e *Engine) EnqueueAt(track *Track, offset time.Duration) {
	if track != nil {
		e.prepare(track)
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if e.next != nil {
		e.finished = append(e.finished, Finished{Track: e.next, Err: nil})
		e.next, e.nextOffset = nil, 0
	}

	switch {
	case track == nil:
	case e.cur == nil:
		e.cur = track
		e.segments = append(e.segments, segment{
			track: track, start: e.cursorLocked(), offset: offset, rate: track.rate,
		})
		e.wantLocked()
	default:
		e.next, e.nextOffset = track, offset
	}
}
