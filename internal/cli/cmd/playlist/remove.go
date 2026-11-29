// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"io"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
)

// removeFromPlaylist removes entries from a playlist by their positions. A position named twice
// removes one entry.
//
// Parameters:
//   - ctx: bounds connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//   - positions: the entries' positions, from 1 as playlist show numbers them.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrNoEntry], or the connect or write failure.
func removeFromPlaylist(ctx context.Context, out io.Writer, dataDir, name string, positions []int) error {
	// A position named twice removes one entry, and the report counts it once.
	positions = slices.Compact(slices.Sorted(slices.Values(positions)))

	fromZero := make([]int, 0, len(positions))
	for _, pos := range positions {
		fromZero = append(fromZero, pos-1)
	}

	return withPlaylists(ctx, dataDir, func(ctx context.Context, svc playlists.Service) error {
		playlist, err := svc.Remove(ctx, name, fromZero)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the playlists errors say what failed.
		}

		return output.Line(out, "Removed %s from %s. It holds %s.\n", format.Count(len(positions), "entry", "entries"),
			playlist.Name, format.Tracks(playlist.Count))
	})
}
