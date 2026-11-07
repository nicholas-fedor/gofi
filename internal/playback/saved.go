// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"cmp"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Saved returns the part of the snapshot that is restored on the next start.
func (s *State) Saved() queue.Saved {
	added := slices.Clone(s.Queue)
	slices.SortFunc(added, func(a, b queue.Entry) int { return cmp.Compare(a.ID, b.ID) })

	index := make(map[uint64]int, len(added))
	saved := queue.Saved{
		Items:    make([]queue.Item, 0, len(added)),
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
