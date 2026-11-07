// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import "time"

// Saved is the playback state that outlives the process.
type Saved struct {
	// Items are the queue entries in the order they were added.
	Items []Item
	// Order is the play order as indexes into Items.
	Order []int
	// Current is the index in Items of the current entry, or -1 when none.
	Current int
	// Position is the elapsed time of the current entry.
	Position time.Duration
	// Volume is the output gain from 0 to 1.
	Volume float64
	// Repeat is the repeat mode.
	Repeat Repeat
	// Shuffle reports whether shuffle mode is on.
	Shuffle bool
}
