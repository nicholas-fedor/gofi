// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

// unavailable reports whether the entry with id is known to be unable to play.
//
// Parameters:
//   - id: the entry.
//
// Returns:
//   - bool: whether the opener reports its item unavailable.
func (c *Controller) unavailable(id uint64) bool {
	entry, ok := c.queue.Entry(id)

	return ok && c.opener.Unavailable(&entry.Item)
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
// to play. It stops at stop and returns it as it is. It tries each entry of the queue once at
// most.
//
// Parameters:
//   - want: the entry playback moves to, or 0 for none.
//   - stop: the entry to stop at, such as the one playback was asked to start, or 0.
//
// Returns:
//   - uint64: the entry, stop, or 0 when every entry left is unavailable or playback ends.
func (c *Controller) playable(want, stop uint64) uint64 {
	for range len(c.queue.Entries) {
		if want == 0 || want == stop || !c.unavailable(want) {
			return want
		}

		want = c.queue.Following(want, c.state.Repeat, false)
	}

	return 0
}

// upcoming returns the first entry from want on, in play order, that has not failed to open and
// is not known to be unable to play. It tries each entry of the queue once at most.
//
// Parameters:
//   - want: the entry playback moves to, or 0 for none.
//
// Returns:
//   - uint64: the entry, or 0 when every entry left is passed over or playback ends.
func (c *Controller) upcoming(want uint64) uint64 {
	for range len(c.queue.Entries) {
		if want == 0 || !c.passed(want) {
			return want
		}

		want = c.queue.Following(want, c.state.Repeat, false)
	}

	return 0
}
