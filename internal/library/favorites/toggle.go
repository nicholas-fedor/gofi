// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
)

// Toggle marks every favorite of a set, or unmarks them all when each is one already, as the
// favorite key does on one row or on the rows the user picked. It reads which of them are
// favorites now, which keeps a press from acting on a mark that is out of date. It writes every
// change in one transaction.
//
// Parameters:
//   - ctx: bounds the queries and the write.
//   - favs: the favorites, as [Resolve] makes them.
//
// Returns:
//   - bool: whether it marked them, false when it unmarked them.
//   - error: a refusal of what cannot be a favorite, or the query or write failure. On a failure
//     nothing changes.
func (l *Library) Toggle(ctx context.Context, favs []Favorite) (bool, error) {
	keys := make([]Key, 0, len(favs))
	for i := range favs {
		keys = append(keys, favs[i].Key())
	}

	found, err := l.Is(ctx, keys)
	if err != nil {
		return false, fmt.Errorf("find favorites: %w", err)
	}

	mark := slices.ContainsFunc(keys, func(key Key) bool { return !found[key] })

	write := func(tx *sql.Tx, i int) (int64, error) { return deleteRow(ctx, tx, keys[i]) }

	if mark {
		err = checkAll(favs)
		if err != nil {
			return false, err
		}

		write = func(tx *sql.Tx, i int) (int64, error) { return l.insertRow(ctx, tx, &favs[i]) }
	}

	var changed int64

	err = l.db.Write(ctx, func(tx *sql.Tx) error {
		for i := range favs {
			written, execErr := write(tx, i)
			if execErr != nil {
				return execErr
			}

			changed += written
		}

		return nil
	})
	if err != nil {
		return false, fmt.Errorf("toggle favorites: %w", err)
	}

	if changed > 0 {
		l.changed()
	}

	return mark, nil
}

// checkAll checks that each favorite of a set can be one, before any is marked.
//
// Parameters:
//   - favs: the favorites.
//
// Returns:
//   - error: the first refusal, or nil.
func checkAll(favs []Favorite) error {
	for i := range favs {
		err := check(&favs[i])
		if err != nil {
			return fmt.Errorf("add favorite: %w", err)
		}
	}

	return nil
}
