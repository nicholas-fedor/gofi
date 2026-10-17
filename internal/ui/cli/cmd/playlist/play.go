// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// playPlaylist replaces the running gofi's queue with the entries of a playlist that can play,
// in order, and plays them. The entries that cannot play, such as those of a removed server, are
// left out.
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
	return send(ctx, out, dataDir, func(ctx context.Context, client *ipc.Client) (string, int, int, error) {
		return client.PlayPlaylist(ctx, name)
	})
}

// shufflePlaylist replaces the running gofi's queue with the entries of a playlist that can
// play, turns shuffle on, and plays them from a random entry.
//
// Parameters:
//   - ctx: bounds connecting and the call.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//
// Returns:
//   - error: as [playPlaylist] returns.
func shufflePlaylist(ctx context.Context, out io.Writer, dataDir, name string) error {
	return send(ctx, out, dataDir, func(ctx context.Context, client *ipc.Client) (string, int, int, error) {
		return client.ShufflePlaylist(ctx, name)
	})
}

// send sends a play to the running gofi and reports it.
//
// Parameters:
//   - ctx: bounds connecting and the call.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - call: the play, which returns the playlist's name, how many entries it queued and how
//     many it left out.
//
// Returns:
//   - error: [ipc.ErrNotRunning], or the connect, call or write failure.
func send(
	ctx context.Context, out io.Writer, dataDir string,
	call func(ctx context.Context, client *ipc.Client) (string, int, int, error),
) error {
	//nolint:wrapcheck // The ipc errors read well as they are, such as "gofi is not running".
	return owner.Running(ctx, dataDir, func(ctx context.Context, client *ipc.Client) error {
		name, played, skipped, err := call(ctx, client)
		if err != nil {
			return err
		}

		left := ""
		if skipped > 0 {
			left = fmt.Sprintf(", leaving out %d unavailable", skipped)
		}

		return output.Line(out, "Playing %s, %s%s.\n", name, tracks(played), left)
	})
}
