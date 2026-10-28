// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// createPlaylist creates an empty playlist.
//
// Parameters:
//   - ctx: bounds connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrExists], or the connect or write failure.
func createPlaylist(ctx context.Context, out io.Writer, dataDir, name string) error {
	return withPlaylists(ctx, dataDir, func(ctx context.Context, svc playlists.Service) error {
		playlist, err := svc.Create(ctx, name)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the playlists errors say what failed.
		}

		return output.Line(out, "Created %s.\n", playlist.Name)
	})
}
