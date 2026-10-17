// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favoritecli

import (
	"context"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Listing favorites.
const (
	// columnGap is the space between the columns of a list.
	columnGap = 2
	// unknown stands for a length that is not known.
	unknown = "-"
)

// List writes one line per favorite of a kind, or of every kind, newest first: its kind when
// every kind is listed, its title or name, artist, album and length, and why it cannot play
// when it cannot, such as source removed.
//
// Parameters:
//   - ctx: bounds the queries and the check.
//   - out: where the list goes.
//   - sess: the session.
//   - kind: the kind, or [favorites.AnyKind] for every kind.
//
// Returns:
//   - error: the query or write failure.
func List(ctx context.Context, out io.Writer, sess *session.Session, kind favorites.Kind) error {
	page, err := favorites.NewLibrary(sess.Store).List(ctx, kind, sources.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return err //nolint:wrapcheck // favorites errors already say what failed.
	}

	if len(page.Items) == 0 {
		if kind == favorites.AnyKind {
			return write(out, "No favorites yet. Mark one with gofi favorite add.\n")
		}

		return write(out, "No favorite %ss yet. Mark one with gofi favorite add.\n", kind)
	}

	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)

	for i := range page.Items {
		fav := &page.Items[i]

		lead := ""
		if kind == favorites.AnyKind {
			lead = fav.Kind.String() + "\t"
		}

		// An album's own title is its album.
		album := fav.Album
		if fav.Kind == favorites.KindAlbum {
			album = ""
		}

		// A favorite that plays ends at its length, so no line ends in spaces.
		status := ""
		if fav.Availability != playlists.Available {
			status = "\t" + fav.Availability.String()
		}

		_, err = fmt.Fprintf(table, "%s%s\t%s\t%s\t%s%s\n", lead, fav.Title, fav.Artist, album,
			clock(fav.Duration), status)
		if err != nil {
			return fmt.Errorf("write favorites: %w", err)
		}
	}

	err = table.Flush()
	if err != nil {
		return fmt.Errorf("write favorites: %w", err)
	}

	return nil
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
