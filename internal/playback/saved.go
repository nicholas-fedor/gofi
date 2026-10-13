// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"cmp"
	"slices"
	"time"
)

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

// Saved returns the part of the snapshot that is restored on the next start.
func (s *State) Saved() Saved {
	added := slices.Clone(s.Queue)
	slices.SortFunc(added, func(a, b Entry) int { return cmp.Compare(a.ID, b.ID) })

	index := make(map[uint64]int, len(added))
	saved := Saved{
		Items:    make([]Item, 0, len(added)),
		Order:    make([]int, 0, len(s.Queue)),
		Current:  -1,
		Position: s.Position,
		Volume:   s.Volume,
		Repeat:   s.Repeat,
		Shuffle:  s.Shuffle,
	}

	for i := range added {
		index[added[i].ID] = i
		saved.Items = append(saved.Items, added[i].Item)
	}

	for i := range s.Queue {
		saved.Order = append(saved.Order, index[s.Queue[i].ID])
	}

	if i, ok := index[s.Current]; ok {
		saved.Current = i
	}

	return saved
}
