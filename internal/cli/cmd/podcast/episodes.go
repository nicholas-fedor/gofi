// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"io"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// unknown stands for a date the feed does not give.
const unknown = "-"

// listEpisodes writes one line per episode of a podcast, newest first. A line starts with the
// episode's number, which podcast play takes. Then it has the date, the length, how far it played,
// and the title.
//
// Parameters:
//   - ctx: bounds the queries.
//   - out: where the list goes.
//   - sess: the session.
//   - name: the podcast's title, part of it, or its feed's address.
//   - limit: the most episodes listed, or 0 for every episode.
//
// Returns:
//   - error: a podcasts error such as [podcasts.ErrNoPodcast], or the query or write failure.
func listEpisodes(ctx context.Context, out io.Writer, sess *session.Session, name string, limit int) error {
	podcast, err := podcasts.Find(ctx, sess.Store, name)
	if err != nil {
		return err //nolint:wrapcheck // podcasts errors already say what failed.
	}

	episodes, err := podcasts.Episodes(ctx, sess.Store, podcast.ID, max(limit, 0))
	if err != nil {
		return err //nolint:wrapcheck // podcasts errors already say what failed.
	}

	if len(episodes) == 0 {
		return output.Line(out, "%s has no episodes yet. Refresh it with gofi podcast refresh.\n", podcast.Title)
	}

	table := output.NewTable(out)

	for i := range episodes {
		episode := &episodes[i]

		table.Row(strconv.Itoa(i+1), dateText(episode.Published), format.ListLength(episode.Duration),
			progressText(episode), episode.Title)
	}

	return table.Flush()
}

// dateText shows an episode's date.
//
// Parameters:
//   - published: when it came out, or the zero time.
//
// Returns:
//   - string: the date, such as 2026-10-09, or - when unknown.
func dateText(published time.Time) string {
	if published.IsZero() {
		return unknown
	}

	return published.Format(time.DateOnly)
}

// progressText shows how far an episode played.
//
// Parameters:
//   - episode: the episode.
//
// Returns:
//   - string: played, at and the position, or new.
func progressText(episode *podcasts.Episode) string {
	switch {
	case episode.Finished:
		return "played"
	case episode.Position > 0:
		return "at " + format.Clock(episode.Position)
	default:
		return "new"
	}
}
