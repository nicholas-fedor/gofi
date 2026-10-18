// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import "context"

// Keeper keeps the favorites for the commands that reach the running gofi, through the same
// library the running gofi marks its rows from, and calls changed after every change that went
// through, such as gofi favorite add, so what marks the favorites can mark them again. The reads
// pass through as they are.
type Keeper struct {
	// Library keeps the favorites and answers the reads.
	*Library

	// changed hears of every change that went through.
	changed func()
}

// NewKeeper returns a keeper of the favorites lib keeps.
//
// Parameters:
//   - lib: the library.
//   - changed: hears of every change that went through.
//
// Returns:
//   - Keeper: the keeper.
func NewKeeper(lib *Library, changed func()) Keeper {
	return Keeper{Library: lib, changed: changed}
}

// Add marks a favorite and tells of the change.
//
// Parameters:
//   - ctx: bounds the write.
//   - fav: the favorite.
//
// Returns:
//   - bool: whether it was not a favorite before.
//   - error: the library's refusal or failure.
func (k Keeper) Add(ctx context.Context, fav *Favorite) (bool, error) {
	added, err := k.Library.Add(ctx, fav)

	return added, k.told(err)
}

// Remove unmarks a favorite and tells of the change.
//
// Parameters:
//   - ctx: bounds the write.
//   - key: the favorite's kind, source and ref.
//
// Returns:
//   - bool: whether it was a favorite.
//   - error: the write failure.
func (k Keeper) Remove(ctx context.Context, key Key) (bool, error) {
	removed, err := k.Library.Remove(ctx, key)

	return removed, k.told(err)
}

// told tells of a change to the favorites that went through.
//
// Parameters:
//   - err: the change's failure, or nil.
//
// Returns:
//   - error: err, as the library returned it.
func (k Keeper) told(err error) error {
	if err == nil {
		k.changed()
	}

	return err
}
