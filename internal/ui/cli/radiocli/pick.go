// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiocli

import (
	"context"
	"io"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// Pick is a station the user picks from radio-browser.info to add.
type Pick struct {
	// ID is the station's UUID, or a short ID a search showed.
	ID string
	// Name is what the user calls the station, or "" for the name the directory gives.
	Name string
	// Genre is the user's genre for the station, or "" for the one its tags make.
	Genre string
	// Country is the user's country code for the station, or "" for the one the directory gives.
	Country string
}

// Add adds a station picked from radio-browser.info, with what the directory lists of it: its
// genre from its first tags, country, codec, bitrate, homepage and UUID, so each play of it tells
// the directory. The command asks the directory itself, then, while gofi runs, the running gofi
// adds the station and its Radio view lists it at once. Otherwise the command adds it to the
// database under the instance lock.
//
// Parameters:
//   - ctx: bounds the request, connecting, opening and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - pick: the station's ID, and the name, genre and country the user gave.
//
// Returns:
//   - error: [ErrUnknownID], [ErrAmbiguousID], the directory's failure, a stations error such as
//     [stations.ErrExists], or the connect, open or write failure.
func (f Finder) Add(ctx context.Context, out io.Writer, dataDir string, pick *Pick) error {
	id, err := f.resolve(pick.ID)
	if err != nil {
		return err
	}

	found, err := f.Directory.Station(ctx, id)
	if err != nil {
		return err //nolint:wrapcheck // The directory's errors say what failed.
	}

	entry, details := stations.Listed(&found)

	if name := strings.TrimSpace(pick.Name); name != "" {
		entry.Name = name
	}

	if pick.Genre != "" {
		details.Genre = pick.Genre
	}

	if pick.Country != "" {
		details.Country = pick.Country
	}

	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper stationKeeper) error {
		added, addErr := keeper.AddStation(ctx, entry.Name, entry.URL, details)
		if addErr != nil {
			return addErr //nolint:wrapcheck // The running gofi's and the stations errors say what failed.
		}

		return write(out, "Added %s.\n", added)
	})
}
