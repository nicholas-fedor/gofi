// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"errors"
)

// Tally counts what adding the stations of a playlist did.
type Tally struct {
	// Added is how many stations were added.
	Added int
	// Skipped is how many were left out, because a station had their name already.
	Skipped int
}

// ImportStations adds the stations of a playlist in order. It leaves out each whose name a
// station has already. It tells of the change when it added any. A failure stops the import, and
// the stations added before it stay.
//
// Parameters:
//   - ctx: bounds the writes.
//   - entries: the stations, as [ReadPlaylist] returns them.
//
// Returns:
//   - Tally: how many were added and how many left out.
//   - error: a stations error such as [ErrBadURL], or the write failure.
func (l *Library) ImportStations(ctx context.Context, entries []Entry) (Tally, error) {
	var tally Tally

	defer func() {
		if tally.Added > 0 {
			l.changed()
		}
	}()

	for _, entry := range entries {
		_, err := l.add(ctx, entry.Name, entry.URL, Details{
			Genre: "", Country: "", Codec: "", Homepage: "", UUID: "", Kbps: 0, Variable: false,
		})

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
