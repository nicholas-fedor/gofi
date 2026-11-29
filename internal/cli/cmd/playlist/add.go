// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// addToPlaylist adds the playing item, or every queued item, to the end of a playlist. While
// gofi runs, they are the running gofi's. Otherwise they are the saved queue's, which gofi
// resumes.
//
// Parameters:
//   - ctx: bounds connecting, the reads and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//   - pick: which of the queue's items to add.
//
// Returns:
//   - error: a playlists error such as [queue.ErrNothingPlaying] or
//     [playlists.ErrNotKept], or the connect, read or write failure.
func addToPlaylist(ctx context.Context, out io.Writer, dataDir, name string, pick queue.Pick) error {
	return withPlaylists(ctx, dataDir, func(ctx context.Context, svc playlists.Service) error {
		added, err := svc.AddPicked(ctx, name, pick)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the playlists errors say what failed.
		}

		left := ""
		if added.Skipped > 0 {
			left = ", leaving out " + format.Count(added.Skipped, "radio station", "radio stations")
		}

		return output.Line(out, "Added %s to %s%s. It holds %s.\n", format.Tracks(added.Added),
			added.Playlist.Name, left, format.Tracks(added.Playlist.Count))
	})
}
