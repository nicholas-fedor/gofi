// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// Play plays an episode in the running gofi, where it stopped: the one episode names, by its
// number in podcast episodes or its title, or else the newest one stopped partway, the newest
// one not finished, or the newest.
//
// Parameters:
//   - ctx: bounds connecting and the call.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the podcast's title, part of it or its feed's address.
//   - episode: the episode, or "".
//
// Returns:
//   - error: [ipc.ErrNotRunning] when no gofi runs, a refusal for a name nothing matches, or
//     the connect or call failure.
func Play(ctx context.Context, out io.Writer, dataDir, name, episode string) error {
	resolved, err := dirs.Resolve(dataDir)
	if err != nil {
		return fmt.Errorf("find socket: %w", err)
	}

	client, err := ipc.Dial(ctx, resolved.Socket())
	if err != nil {
		return err //nolint:wrapcheck // The ipc errors read well as they are, such as "gofi is not running".
	}

	title, podcast, resumed, err := client.PlayPodcast(ctx, name, episode)
	if err == nil {
		where := ""
		if resumed > 0 {
			where = " at " + clock(resumed)
		}

		err = write(out, "Playing %s from %s%s.\n", title, podcast, where)
	}

	return errors.Join(err, client.Close())
}
