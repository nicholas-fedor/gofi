// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// Tally counts what adding the stations of a playlist did.
type Tally struct {
	// Added is how many stations were added.
	Added int
	// Skipped is how many were left out, because a station had their name already.
	Skipped int
}

// AddAll adds the stations of a playlist in order, leaving out each whose name a station has
// already. A failure stops the import, and the stations added before it stay.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - entries: the stations, as [ReadPlaylist] returns them.
//
// Returns:
//   - Tally: how many were added and how many left out.
//   - error: a stations error such as [ErrBadURL], or the write failure.
func AddAll(ctx context.Context, db *store.Store, entries []Entry) (Tally, error) {
	var tally Tally

	for _, entry := range entries {
		_, err := Add(ctx, db, entry.Name, entry.URL)

		switch {
		case errors.Is(err, ErrExists):
			tally.Skipped++
		case err != nil:
			return tally, err
		default:
			tally.Added++
		}
	}

	return tally, nil
}
