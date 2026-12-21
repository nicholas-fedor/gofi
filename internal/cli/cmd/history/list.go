// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"context"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// Listing plays.
const (
	// unknown stands for a length that is not known.
	unknown = "-"
	// startedLayout shows when a play started, to the minute.
	startedLayout = "2006-01-02 15:04"
)

// listPlays writes the newest plays, one per line, with when each started and its title, artist,
// album, and length. A station's play shows the station's name, and the stream title it named when
// the play counted in the artist's place.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the list goes.
//   - sess: the session.
//   - limit: the most plays to list, or 0 for every play.
//
// Returns:
//   - error: the query or write failure.
func listPlays(ctx context.Context, out io.Writer, sess *session.Session, limit int) error {
	page, err := history.NewLog(sess.Store).List(ctx, catalog.ListQuery{Offset: 0, Limit: max(limit, 0)})
	if err != nil {
		return err //nolint:wrapcheck // history errors already say what failed.
	}

	if len(page.Items) == 0 {
		return output.Line(out, "No plays yet.\n")
	}

	table := output.NewTable(out)

	for i := range page.Items {
		play := &page.Items[i]

		artist := play.Artist
		if play.StreamTitle != "" {
			artist = play.StreamTitle
		}

		table.Row(play.Started.Format(startedLayout), play.Title, artist, play.Album, length(play.Duration))
	}

	err = table.Flush()
	if err != nil {
		return err
	}

	if len(page.Items) < page.Total {
		return output.Line(out, "The %d newest of %s.\n", len(page.Items), plays(page.Total))
	}

	return nil
}

// length shows a play's length as a clock.
//
// Parameters:
//   - duration: the length.
//
// Returns:
//   - string: the clock, or - when the length is unknown.
func length(duration time.Duration) string {
	if duration <= 0 {
		return unknown
	}

	return format.Clock(duration)
}
