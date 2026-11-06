// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Replace stores items, then runs commit, such as the database write that records them. When
// commit fails, Replace puts every item back as it was before: an item that held a value gets it
// again, and an item that held none is removed. The store and what commit writes thus agree
// either way. A cancel of ctx does not stop the put back. With no items, Replace runs commit
// alone and never calls store, which may then be nil.
//
// Parameters:
//   - ctx: bounds the store's calls and commit.
//   - store: the secrets store.
//   - items: the credentials by item name.
//   - commit: the write the items belong with, run once they are stored.
//
// Returns:
//   - error: the store's failure, which runs no commit and leaves every item as it was, or the
//     commit failure joined with any failure to put the items back.
func Replace(ctx context.Context, store Store, items map[string]Secret, commit func(ctx context.Context) error) error {
	if len(items) == 0 {
		return commit(ctx)
	}

	names := slices.Sorted(maps.Keys(items))

	earlier, err := heldValues(ctx, store, names)
	if err != nil {
		return err
	}

	err = store.Set(ctx, items)
	if err != nil {
		return err //nolint:wrapcheck // The caller wraps it once.
	}

	err = commit(ctx)
	if err == nil {
		return nil
	}

	// A commit that fails because ctx ended still has its items put back.
	restore := context.WithoutCancel(ctx)
	unheld := slices.DeleteFunc(names, func(item string) bool {
		_, held := earlier[item]

		return held
	})

	putBack := errors.Join(store.Set(restore, earlier), store.Delete(restore, unheld...))
	if putBack != nil {
		return errors.Join(err, fmt.Errorf("put back: %w", putBack))
	}

	return err
}
