// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// playPlaylist replaces the running gofi's queue with the entries of a playlist that can play,
// and reports what plays. In order, they play from the first entry. Shuffled, shuffle turns on
// and they play from a random entry. The entries that cannot play, such as those of a removed
// server, are left out.
//
// Parameters:
//   - ctx: bounds connecting and the call.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//   - shuffle: whether the playlist plays shuffled, as --shuffle asks.
//
// Returns:
//   - error: [ipc.ErrNotRunning] when no gofi runs, a refusal for a name nothing has or a
//     playlist with nothing that can play, or the connect, call or write failure.
func playPlaylist(ctx context.Context, out io.Writer, dataDir, name string, shuffle bool) error {
	//nolint:wrapcheck // The ipc errors read well as they are, such as "gofi is not running".
	return session.Running(ctx, dataDir, func(ctx context.Context, client *ipc.Client) error {
		played, err := playlists.Remote{Client: client}.Play(ctx, name, shuffle)
		if err != nil {
			return err
		}

		left := ""
		if played.Skipped > 0 {
			left = fmt.Sprintf(", leaving out %d unavailable", played.Skipped)
		}

		return output.Line(out, "Playing %s, %s%s.\n", played.Name, format.Tracks(played.Played), left)
	})
}
