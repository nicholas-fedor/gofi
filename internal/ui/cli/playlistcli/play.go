// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistcli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// Play replaces the running gofi's queue with the entries of a playlist that can play, in
// order, and plays them. The entries that cannot play, such as those of a removed server, are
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
func Play(ctx context.Context, out io.Writer, dataDir, name string) error {
	return send(ctx, out, dataDir, func(client *ipc.Client) (string, int, int, error) {
		return client.PlayPlaylist(ctx, name)
	})
}

// Shuffle replaces the running gofi's queue with the entries of a playlist that can play, turns
// shuffle on, and plays them from a random entry.
//
// Parameters:
//   - ctx: bounds connecting and the call.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//
// Returns:
//   - error: as [Play] returns.
func Shuffle(ctx context.Context, out io.Writer, dataDir, name string) error {
	return send(ctx, out, dataDir, func(client *ipc.Client) (string, int, int, error) {
		return client.ShufflePlaylist(ctx, name)
	})
}

// send sends a play to the running gofi and reports it.
//
// Parameters:
//   - ctx: bounds connecting.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - call: the play, which returns the playlist's name, how many entries it queued and how
//     many it left out.
//
// Returns:
//   - error: [ipc.ErrNotRunning], or the connect, call or write failure.
func send(
	ctx context.Context, out io.Writer, dataDir string, call func(client *ipc.Client) (string, int, int, error),
) error {
	resolved, err := dirs.Resolve(dataDir)
	if err != nil {
		return fmt.Errorf("find socket: %w", err)
	}

	client, err := ipc.Dial(ctx, resolved.Socket())
	if err != nil {
		return err //nolint:wrapcheck // The ipc errors read well as they are, such as "gofi is not running".
	}

	name, played, skipped, err := call(client)
	if err == nil {
		left := ""
		if skipped > 0 {
			left = fmt.Sprintf(", leaving out %d unavailable", skipped)
		}

		err = write(out, "Playing %s, %s%s.\n", name, tracks(played), left)
	}

	return errors.Join(err, client.Close())
}
