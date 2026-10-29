// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// playEpisode plays an episode in the running gofi, from where it stopped. It plays the one
// episode names, by its number in podcast episodes or its title. Without one, it plays the newest
// episode stopped partway, else the newest one not finished, else the newest.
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
func playEpisode(ctx context.Context, out io.Writer, dataDir, name, episode string) error {
	//nolint:wrapcheck // The ipc errors read well as they are, such as "gofi is not running".
	return owner.Running(ctx, dataDir, func(ctx context.Context, client *ipc.Client) error {
		played, err := podcasts.Remote{Client: client}.Play(ctx, name, episode)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's errors say what failed.
		}

		where := ""
		if played.Resumed > 0 {
			where = " at " + format.Clock(played.Resumed)
		}

		return output.Line(out, "Playing %s from %s%s.\n", played.Title, played.Podcast, where)
	})
}
