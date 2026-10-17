// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

// Skipper knows, without I/O, which queue items cannot play, such as a video its source found
// removed or private. An [Opener] that is also a Skipper lets playback pass over such entries as
// it moves forward, without opening them and without counting them toward the failures in a row
// that end playback.
type Skipper interface {
	// Unavailable reports whether item is known to be unable to play. It must answer at once,
	// without I/O, since the controller asks on its own goroutine.
	Unavailable(item *Item) bool
}

// unavailable reports whether the entry with id is known to be unable to play.
//
// Parameters:
//   - id: the entry.
//
// Returns:
//   - bool: whether the opener's [Skipper] reports its item unavailable, false without one.
func (c *Controller) unavailable(id uint64) bool {
	if c.skipper == nil {
		return false
	}

	entry, ok := c.queue.entry(id)

	return ok && c.skipper.Unavailable(&entry.Item)
}

// passed reports whether playback moving forward passes over an entry: one that failed to open,
// or one known to be unable to play.
//
// Parameters:
//   - id: the entry.
//
// Returns:
//   - bool: whether playback passes over it.
func (c *Controller) passed(id uint64) bool {
	_, failed := c.failures[id]

	return failed || c.unavailable(id)
}

// playable returns the first entry from want on, in play order, that is not known to be unable
// to play, stopping at stop, which it returns as it is. It tries each entry of the queue once at
// most.
//
// Parameters:
//   - want: the entry playback moves to, or 0 for none.
//   - stop: the entry to stop at, such as the one playback was asked to start, or 0.
//
// Returns:
//   - uint64: the entry, stop, or 0 when every entry left is unavailable or playback ends.
func (c *Controller) playable(want, stop uint64) uint64 {
	for range len(c.queue.entries) {
		if want == 0 || want == stop || !c.unavailable(want) {
			return want
		}

		want = c.queue.following(want, c.state.Repeat, false)
	}

	return 0
}
