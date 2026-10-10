// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/nicholas-fedor/gofi/internal/podcasts"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// Listing podcasts.
const (
	// columnGap is the space between the columns of a list.
	columnGap = 2
	// dateLayout shows an episode's date.
	dateLayout = time.DateOnly
	// noDate stands for an episode's date the feed does not give.
	noDate = "-"
)

// Episodes writes one line per episode of a podcast, newest first: its number, which podcast
// play takes, its date, its length, how far it played, and its title.
//
// Parameters:
//   - ctx: bounds the queries.
//   - out: where the list goes.
//   - sess: the session.
//   - name: the podcast's title, part of it or its feed's address.
//   - limit: the most episodes listed, or 0 for every episode.
//
// Returns:
//   - error: a podcasts error such as [podcasts.ErrNoPodcast], or the query or write failure.
func Episodes(ctx context.Context, out io.Writer, sess *session.Session, name string, limit int) error {
	podcast, err := podcasts.Find(ctx, sess.Store, name)
	if err != nil {
		return err //nolint:wrapcheck // podcasts errors already say what failed.
	}

	episodes, err := podcasts.Episodes(ctx, sess.Store, podcast.ID, max(limit, 0))
	if err != nil {
		return err //nolint:wrapcheck // podcasts errors already say what failed.
	}

	if len(episodes) == 0 {
		return write(out, "%s has no episodes yet. Refresh it with gofi podcast refresh.\n", podcast.Title)
	}

	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)

	for i := range episodes {
		episode := &episodes[i]

		_, err = fmt.Fprintf(table, "%d\t%s\t%s\t%s\t%s\n", i+1, dateText(episode.Published),
			clock(episode.Duration), progressText(episode), episode.Title)
		if err != nil {
			return fmt.Errorf("write episodes: %w", err)
		}
	}

	return flush(table)
}

// List writes one line per podcast: its title, its author, how many episodes gofi keeps of it,
// and its feed's address without the query string, where a private feed's token rides.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the list goes.
//   - sess: the session.
//
// Returns:
//   - error: the query or write failure.
func List(ctx context.Context, out io.Writer, sess *session.Session) error {
	all, err := podcasts.List(ctx, sess.Store)
	if err != nil {
		return err //nolint:wrapcheck // podcasts errors already say what failed.
	}

	if len(all) == 0 {
		return write(out, "No podcasts yet. Add one with gofi podcast add.\n")
	}

	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)

	for _, podcast := range all {
		_, err = fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", podcast.Title, podcast.Author, episodeCount(podcast.Episodes),
			httpx.RedactURL(podcast.FeedURL))
		if err != nil {
			return fmt.Errorf("write podcasts: %w", err)
		}
	}

	return flush(table)
}

// clock shows a length as H:MM:SS, or M:SS under an hour.
//
// Parameters:
//   - length: the length.
//
// Returns:
//   - string: the clock, or - when the length is unknown.
func clock(length time.Duration) string {
	if length <= 0 {
		return noDate
	}

	hours, minutes, rest := length/time.Hour, length%time.Hour/time.Minute, length%time.Minute/time.Second

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, rest)
	}

	return fmt.Sprintf("%d:%02d", minutes, rest)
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
		return noDate
	}

	return published.Format(dateLayout)
}

// episodeCount counts episodes in words.
//
// Parameters:
//   - count: how many.
//
// Returns:
//   - string: such as 1 episode or 200 episodes.
func episodeCount(count int) string {
	if count == 1 {
		return "1 episode"
	}

	return strconv.Itoa(count) + " episodes"
}

// flush writes out a table.
//
// Parameters:
//   - table: the table.
//
// Returns:
//   - error: the write failure.
func flush(table *tabwriter.Writer) error {
	err := table.Flush()
	if err != nil {
		return fmt.Errorf("write list: %w", err)
	}

	return nil
}

// newCount counts new episodes in words.
//
// Parameters:
//   - count: how many, at least 1.
//
// Returns:
//   - string: such as 1 new episode or 3 new episodes.
func newCount(count int) string {
	if count == 1 {
		return "1 new episode"
	}

	return strconv.Itoa(count) + " new episodes"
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
		return "at " + clock(episode.Position)
	default:
		return "new"
	}
}
