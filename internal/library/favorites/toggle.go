// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Toggle marks every favorite of a set, or unmarks them all when each is one already.
//
// It reads which of them are favorites now. That keeps a press from acting on a mark that is out of
// date. It changes the favorites a server keeps on the server first and then writes every change in
// one transaction.
//
// Parameters:
//   - ctx: bounds the queries and the write.
//   - favs: the favorites.
//
// Returns:
//   - bool: whether it marked them, false when it unmarked them.
//   - error: a refusal of what cannot be a favorite, a refusal without the running gofi of a
//     favorite a server keeps, a failure for a server gofi is not connected to, the server's
//     failure, or the query or write failure. On a failure gofi's favorites stay as they were.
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

	write := func(tx *sql.Tx) (int64, error) { return deleteRows(ctx, tx, keys) }
	tell := source.Starrer.Unstar

	if mark {
		err = checkAll(favs)
		if err != nil {
			return false, err
		}

		marks := make([]*Favorite, 0, len(favs))
		for i := range favs {
			marks = append(marks, &favs[i])
		}

		write = func(tx *sql.Tx) (int64, error) { return l.insertRows(ctx, tx, marks) }
		tell = source.Starrer.Star
	}

	err = l.onServers(ctx, keys, tell)
	if err != nil {
		return false, err
	}

	var changed int64

	err = l.db.Write(ctx, func(tx *sql.Tx) error {
		var execErr error

		changed, execErr = write(tx)

		return execErr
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
