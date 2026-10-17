// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistcli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Listing playlists.
const (
	// columnGap is the space between the columns of a list.
	columnGap = 2
	// unknown stands for a length or date that is not known.
	unknown = "-"
)

// List writes one line per playlist: its name, how many entries it holds, their total length,
// and when it last changed.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the list goes.
//   - sess: the session.
//
// Returns:
//   - error: the query or write failure.
func List(ctx context.Context, out io.Writer, sess *session.Session) error {
	all, err := playlists.NewLibrary(sess.Store).List(ctx)
	if err != nil {
		return err //nolint:wrapcheck // playlists errors already say what failed.
	}

	if len(all) == 0 {
		return write(out, "No playlists yet. Create one with gofi playlist create.\n")
	}

	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)

	for i := range all {
		_, err = fmt.Fprintf(table, "%s\t%s\t%s\tupdated %s\n", all[i].Name, tracks(all[i].Count),
			clock(all[i].Duration), all[i].Updated.Format(time.DateOnly))
		if err != nil {
			return fmt.Errorf("write playlists: %w", err)
		}
	}

	return flush(table)
}

// Show writes a playlist's name, size and length, then one line per entry: its position, which
// playlist remove and move take, its title, artist, album and length, and why it cannot play
// when it cannot, such as source removed for an entry of a removed server.
//
// Parameters:
//   - ctx: bounds the queries and the check.
//   - out: where the list goes.
//   - sess: the session.
//   - name: the playlist's name.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrNoPlaylist], or the query or write failure.
func Show(ctx context.Context, out io.Writer, sess *session.Session, name string) error {
	lib := playlists.NewLibrary(sess.Store)

	playlist, err := lib.Find(ctx, name)
	if err != nil {
		return err //nolint:wrapcheck // playlists errors already say what failed.
	}

	page, err := lib.Entries(ctx, playlist.ID, sources.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return err //nolint:wrapcheck // playlists errors already say what failed.
	}

	unavailable := 0

	for i := range page.Items {
		if page.Items[i].Availability != playlists.Available {
			unavailable++
		}
	}

	note := ""
	if unavailable > 0 {
		note = fmt.Sprintf(", %d unavailable", unavailable)
	}

	err = write(out, "%s: %s, %s%s\n", playlist.Name, tracks(playlist.Count), clock(playlist.Duration), note)
	if err != nil || len(page.Items) == 0 {
		return err
	}

	return writeEntries(out, page.Items)
}

// writeEntries writes one line per entry, as [Show] describes.
//
// Parameters:
//   - out: where the lines go.
//   - entries: the entries.
//
// Returns:
//   - error: the write failure.
func writeEntries(out io.Writer, entries []playlists.Entry) error {
	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)

	for i := range entries {
		entry := &entries[i]

		// An entry that plays ends at its length, so no line ends in spaces.
		status := ""
		if entry.Availability != playlists.Available {
			status = "\t" + entry.Availability.String()
		}

		_, err := fmt.Fprintf(table, "%d\t%s\t%s\t%s\t%s%s\n", entry.Position+1, entry.Item.Title,
			entry.Item.Artist, entry.Item.Album, clock(entry.Item.Duration), status)
		if err != nil {
			return fmt.Errorf("write entries: %w", err)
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
		return unknown
	}

	hours, minutes, rest := length/time.Hour, length%time.Hour/time.Minute, length%time.Minute/time.Second

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, rest)
	}

	return fmt.Sprintf("%d:%02d", minutes, rest)
}

// count counts things in words.
//
// Parameters:
//   - n: how many.
//   - one: the word for one.
//   - many: the word for any other number.
//
// Returns:
//   - string: such as 1 entry or 3 entries.
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}

	return strconv.Itoa(n) + " " + many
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

// tracks counts a playlist's entries in words.
//
// Parameters:
//   - n: how many.
//
// Returns:
//   - string: such as 1 track or 12 tracks.
func tracks(n int) string {
	return count(n, "track", "tracks")
}
