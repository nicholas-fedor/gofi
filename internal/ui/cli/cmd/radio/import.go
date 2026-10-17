// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// importStations adds every station of an M3U or PLS playlist, skipping names already in use.
// The command reads the playlist itself, so a relative path names a file in its working
// directory. While gofi runs, the running gofi adds the stations, and its Radio view lists them
// at once.
//
// Parameters:
//   - ctx: bounds connecting, opening and the writes.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - path: the playlist file.
//
// Returns:
//   - error: [stations.ErrNoEntries], or the read, connect, open or write failure.
func importStations(ctx context.Context, out io.Writer, dataDir, path string) error {
	entries, err := readPlaylist(path)
	if err != nil {
		return err
	}

	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper stationKeeper) error {
		tally, importErr := keeper.ImportStations(ctx, entries)
		if importErr != nil {
			return importErr //nolint:wrapcheck // The running gofi's and the stations errors say what failed.
		}

		return output.Line(out, "Added %d stations, skipped %d already added.\n", tally.Added, tally.Skipped)
	})
}

// readPlaylist reads the stations of an M3U or PLS playlist file.
//
// Parameters:
//   - path: the playlist file.
//
// Returns:
//   - []stations.Entry: the stations, in playlist order.
//   - error: [stations.ErrNoEntries], or the read failure.
func readPlaylist(path string) ([]stations.Entry, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open playlist: %w", err)
	}

	defer func() { _ = file.Close() }()

	entries, err := stations.ReadPlaylist(file)
	if err != nil {
		return nil, err //nolint:wrapcheck // stations errors already say what failed.
	}

	return entries, nil
}
