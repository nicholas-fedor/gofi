// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resume

import (
	"context"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Forget drops every saved queue entry whose source is key, such as the entries of a source the
// user removed, and keeps the rest in their added and play order.
//
// When the current entry is dropped, the next entry kept in play order becomes current from its
// start, such as when the current entry is removed during playback. When no entry that is kept
// follows, the first of them becomes current if the queue repeats, and none does otherwise. A queue
// without entries from key is left as it is.
//
// It loads the queue, changes it, and saves it whole, because the saved current entry refers to its
// row by position, which deleting rows would shift. The caller holds the instance lock, so no
// running gofi saves its queue between the load and the save.
//
// Parameters:
//   - ctx: bounds the load and the save.
//   - db: the store.
//   - key: the source key whose entries to drop, such as "subsonic:3".
//
// Returns:
//   - error: the load or save failure.
func Forget(ctx context.Context, db *store.Store, key string) error {
	saved, err := load(ctx, db)
	if err != nil {
		return fmt.Errorf("forget %s: %w", key, err)
	}

	kept, ok := without(&saved, key)
	if !ok {
		return nil
	}

	err = saveQueue(ctx, db, &kept)
	if err != nil {
		return fmt.Errorf("forget %s: %w", key, err)
	}

	return nil
}

// without returns saved without the entries whose source is key.
//
// Parameters:
//   - saved: the saved state.
//   - key: the source key whose entries to drop.
//
// Returns:
//   - queue.Saved: the state without those entries, with the play order and the current entry
//     remapped to the kept ones.
//   - bool: whether any entry was dropped.
func without(saved *queue.Saved, key string) (queue.Saved, bool) {
	index, items := keep(saved.Items, key)
	if len(items) == len(saved.Items) {
		return *saved, false
	}

	kept := *saved

	kept.Items, kept.Order = items, remap(saved.Order, index)

	if current := remap([]int{saved.Current}, index); len(current) == 1 {
		kept.Current = current[0]

		return kept, true
	}

	kept.Current, kept.Position = following(saved, index), 0

	return kept, true
}

// keep returns the entries whose source is not key, and where each entry ends up.
//
// Parameters:
//   - items: the entries, in added order.
//   - key: the source key whose entries to drop.
//
// Returns:
//   - []int: each entry's index among the kept entries, or -1 for a dropped one.
//   - []queue.Item: the kept entries, in added order.
func keep(items []queue.Item, key string) ([]int, []queue.Item) {
	index := make([]int, 0, len(items))
	kept := make([]queue.Item, 0, len(items))

	for i := range items {
		if items[i].Source == key {
			index = append(index, -1)

			continue
		}

		index = append(index, len(kept))
		kept = append(kept, items[i])
	}

	return index, kept
}

// remap returns the entries of a list that were kept, as their indexes among the kept entries.
//
// Parameters:
//   - entries: entry indexes, such as a play order.
//   - index: each entry's index among the kept entries, or -1 for a dropped one.
//
// Returns:
//   - []int: the kept entries' new indexes, in the order of entries.
func remap(entries, index []int) []int {
	kept := make([]int, 0, len(entries))

	for _, i := range entries {
		if i >= 0 && i < len(index) && index[i] >= 0 {
			kept = append(kept, index[i])
		}
	}

	return kept
}

// following returns the new index of the first entry that is kept and plays after the saved current
// entry, wrapping to the start of the play order when the queue repeats.
//
// Parameters:
//   - saved: the saved state, whose current entry was dropped.
//   - index: each entry's index among the kept entries, or -1 for a dropped one.
//
// Returns:
//   - int: the new current entry, or -1 for none.
func following(saved *queue.Saved, index []int) int {
	pos := slices.Index(saved.Order, saved.Current)
	if pos < 0 {
		return -1
	}

	after := saved.Order[pos+1:]
	if saved.Repeat != queue.RepeatOff {
		after = append(slices.Clone(after), saved.Order[:pos]...)
	}

	if next := remap(after, index); len(next) > 0 {
		return next[0]
	}

	return -1
}
