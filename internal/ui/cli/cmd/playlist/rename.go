// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// renamePlaylist renames a playlist.
//
// Parameters:
//   - ctx: bounds connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//   - newName: its new name.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrNoPlaylist], or the connect or write
//     failure.
func renamePlaylist(ctx context.Context, out io.Writer, dataDir, name, newName string) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper playlistKeeper) error {
		playlist, err := keeper.RenamePlaylist(ctx, name, newName)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the playlists errors say what failed.
		}

		return output.Line(out, "Renamed %s to %s.\n", playlists.Clean(name), playlist.Name)
	})
}
