// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// showPlaylist writes a playlist's name, size and length, then one line per entry. A line holds
// the entry's position, which playlist remove and move take. Then it holds the title, artist,
// album and length. An entry that cannot play also says why, such as source removed for an entry
// of a removed server.
//
// Parameters:
//   - ctx: bounds the queries and the check.
//   - out: where the list goes.
//   - sess: the session.
//   - name: the playlist's name.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrNoPlaylist], or the query or write failure.
func showPlaylist(ctx context.Context, out io.Writer, sess *session.Session, name string) error {
	lib := playlists.NewLibrary(sess.Store, resume.LoadFrom(sess.Store))

	playlist, err := lib.Find(ctx, name)
	if err != nil {
		return err //nolint:wrapcheck // playlists errors already say what failed.
	}

	page, err := lib.Entries(ctx, playlist.ID, catalog.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return err //nolint:wrapcheck // playlists errors already say what failed.
	}

	unavailable := 0

	for i := range page.Items {
		if page.Items[i].Availability != availability.Available {
			unavailable++
		}
	}

	note := ""
	if unavailable > 0 {
		note = fmt.Sprintf(", %d unavailable", unavailable)
	}

	err = output.Line(out, "%s: %s, %s%s\n", playlist.Name, format.Tracks(playlist.Count),
		format.ListLength(playlist.Duration), note)
	if err != nil || len(page.Items) == 0 {
		return err
	}

	return writeEntries(out, page.Items)
}

// writeEntries writes one line per entry. A line holds the entry's position, which playlist
// remove and move take. Then it holds the title, artist, album and length. An entry that cannot
// play also says why, such as source removed for an entry of a removed server.
//
// Parameters:
//   - out: where the lines go.
//   - entries: the entries.
//
// Returns:
//   - error: the write failure.
func writeEntries(out io.Writer, entries []playlists.Entry) error {
	table := output.NewTable(out)

	for i := range entries {
		entry := &entries[i]

		cells := []string{
			strconv.Itoa(entry.Position + 1), entry.Item.Title, entry.Item.Artist, entry.Item.Album,
			format.ListLength(entry.Item.Duration),
		}

		// An entry that plays ends at its length, so no line ends in spaces.
		if entry.Availability != availability.Available {
			cells = append(cells, entry.Availability.String())
		}

		table.Row(cells...)
	}

	return table.Flush()
}
