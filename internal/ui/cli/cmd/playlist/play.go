// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// playPlaylist replaces the running gofi's queue with the entries of a playlist that can play,
// in order. Then it plays them. The entries that cannot play, such as those of a removed server,
// are left out.
//
// Parameters:
//   - ctx: bounds connecting and the call.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//
// Returns:
//   - error: [ipc.ErrNotRunning] when no gofi runs, a refusal for a name nothing has or a
//     playlist with nothing that can play, or the connect or call failure.
func playPlaylist(ctx context.Context, out io.Writer, dataDir, name string) error {
	return send(ctx, out, dataDir, name, false)
}

// shufflePlaylist replaces the running gofi's queue with the entries of a playlist that can
// play. It turns shuffle on and plays them from a random entry.
//
// Parameters:
//   - ctx: bounds connecting and the call.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//
// Returns:
//   - error: [ipc.ErrNotRunning] when no gofi runs, a refusal for a name nothing has or a
//     playlist with nothing that can play, or the connect or call failure.
func shufflePlaylist(ctx context.Context, out io.Writer, dataDir, name string) error {
	return send(ctx, out, dataDir, name, true)
}

// send sends a play to the running gofi and reports it.
//
// Parameters:
//   - ctx: bounds connecting and the call.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//   - shuffle: whether to shuffle the playlist.
//
// Returns:
//   - error: [ipc.ErrNotRunning], or the connect, call or write failure.
func send(ctx context.Context, out io.Writer, dataDir, name string, shuffle bool) error {
	//nolint:wrapcheck // The ipc errors read well as they are, such as "gofi is not running".
	return owner.Running(ctx, dataDir, func(ctx context.Context, client *ipc.Client) error {
		played, err := playlists.Remote{Client: client}.Play(ctx, name, shuffle)
		if err != nil {
			return err
		}

		left := ""
		if played.Skipped > 0 {
			left = fmt.Sprintf(", leaving out %d unavailable", played.Skipped)
		}

		return output.Line(out, "Playing %s, %s%s.\n", played.Name, tracks(played.Played), left)
	})
}
