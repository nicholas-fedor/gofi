// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// listPodcasts writes one line per podcast. A line holds the podcast's title and author, how many
// episodes gofi keeps of it, and its feed's address as [private.Shown] shows it. The address leaves
// out user info, query string, and fragment, so no private feed's token shows.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the list goes.
//   - sess: the session.
//
// Returns:
//   - error: the query or write failure.
func listPodcasts(ctx context.Context, out io.Writer, sess *session.Session) error {
	all, err := podcasts.List(ctx, sess.Store)
	if err != nil {
		return err //nolint:wrapcheck // podcasts errors already say what failed.
	}

	if len(all) == 0 {
		return output.Line(out, "No podcasts yet. Add one with gofi podcast add.\n")
	}

	table := output.NewTable(out)

	for _, podcast := range all {
		table.Row(podcast.Title, podcast.Author, episodeCount(podcast.Episodes), private.Shown(podcast.FeedURL))
	}

	return table.Flush()
}

// episodeCount counts episodes in words.
//
// Parameters:
//   - n: how many.
//
// Returns:
//   - string: such as 1 episode or 200 episodes.
func episodeCount(n int) string {
	return format.Count(n, "episode", "episodes")
}
