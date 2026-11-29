// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// unknown stands for a length that is not known.
const unknown = "-"

// listFavorites writes one line per favorite of kind, newest first. A line holds the favorite's
// kind when every kind is listed. Then it holds the title or name, artist, album and length. A
// favorite that cannot play also says why, such as source removed.
//
// Parameters:
//   - ctx: bounds the queries and the check.
//   - out: where the list goes.
//   - sess: the session.
//   - kind: the kind, or [favorites.AnyKind] for every kind.
//
// Returns:
//   - error: the query or write failure.
func listFavorites(ctx context.Context, out io.Writer, sess *session.Session, kind favorites.Kind) error {
	lib := favorites.NewLibrary(sess.Store, resume.LoadFrom(sess.Store))

	page, err := lib.List(ctx, kind, catalog.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return err //nolint:wrapcheck // favorites errors already say what failed.
	}

	if len(page.Items) == 0 {
		if kind == favorites.AnyKind {
			return output.Line(out, "No favorites yet. Mark one with gofi favorite add.\n")
		}

		return output.Line(out, "No favorite %ss yet. Mark one with gofi favorite add.\n", kind)
	}

	table := output.NewTable(out)

	for i := range page.Items {
		fav := &page.Items[i]

		var cells []string

		if kind == favorites.AnyKind {
			cells = append(cells, fav.Kind.String())
		}

		// An album's own title is its album.
		album := fav.Album
		if fav.Kind == favorites.KindAlbum {
			album = ""
		}

		cells = append(cells, fav.Title, fav.Artist, album, length(fav))

		// A favorite that plays ends at its length, so no line ends in spaces.
		if fav.Availability != availability.Available {
			cells = append(cells, fav.Availability.String())
		}

		table.Row(cells...)
	}

	return table.Flush()
}

// length shows a favorite's length as a clock.
//
// Parameters:
//   - fav: the favorite.
//
// Returns:
//   - string: the clock, or - when the length is unknown.
func length(fav *favorites.Favorite) string {
	if fav.Duration <= 0 {
		return unknown
	}

	return format.Clock(fav.Duration)
}
