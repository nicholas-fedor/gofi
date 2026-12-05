// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sleep

import "time"

// Timer is when playback pauses on its own: at a time, at the end of the track that plays, or
// never. The zero Timer is off.
type Timer struct {
	// At is when playback pauses, or the zero time.
	At time.Time
	// TrackEnd reports whether playback stops at the end of the track that plays, whichever track
	// that is when it ends.
	TrackEnd bool
}

// In returns a timer that runs out a duration after now.
//
// Parameters:
//   - now: the time the timer is set.
//   - wait: how long until it runs out.
//
// Returns:
//   - Timer: the timer.
func In(now time.Time, wait time.Duration) Timer {
	return Timer{At: now.Add(wait), TrackEnd: false}
}

// Due reports whether the timer has run out by now. A timer for the end of a track never runs
// out by the clock.
//
// Parameters:
//   - now: the time to check against.
//
// Returns:
//   - bool: whether the timer's time has come.
func (t Timer) Due(now time.Time) bool {
	return !t.At.IsZero() && !now.Before(t.At)
}

// Left returns how long the timer runs from now, never less than 0.
//
// Parameters:
//   - now: the time to count from.
//
// Returns:
//   - [time.Duration]: the time left, or 0 for a timer with no time.
func (t Timer) Left(now time.Time) time.Duration {
	if t.At.IsZero() {
		return 0
	}

	return max(t.At.Sub(now), 0)
}

// On reports whether the timer is set, to a time or to the end of a track.
//
// Returns:
//   - bool: whether the timer is set.
func (t Timer) On() bool {
	return t.TrackEnd || !t.At.IsZero()
}
