// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// moveInPlaylist moves an entry of a playlist to another position.
//
// Parameters:
//   - ctx: bounds connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//   - from: the entry's position, from 1 as playlist show numbers them.
//   - to: its new position, from 1.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrNoEntry], or the connect or write failure.
func moveInPlaylist(ctx context.Context, out io.Writer, dataDir, name string, from, to int) error {
	return withPlaylists(ctx, dataDir, func(ctx context.Context, svc playlists.Service) error {
		playlist, err := svc.Move(ctx, name, from-1, to-1)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the playlists errors say what failed.
		}

		return output.Line(out, "Moved entry %d of %s to %d.\n", from, playlist.Name, to)
	})
}
