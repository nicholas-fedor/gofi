// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// errRepeats is returned for a listing with two pages in a row that have no new row.
var errRepeats = errors.New("the server lists the same rows again and again")

// copyPages reads a whole listing a page of 500 rows at a time and hands each page's rows on.
//
// A row the listing gives twice, such as when it shifts between two pages, is handed on once. The
// listing ends at an empty page, or at a page with a new row that reaches the size the listing tells.
//
// A page without a new row is passed over, since a library that changes during the copy moves rows to later
// pages. A second one in a row fails the copy, since the server then seems to ignore the offset.
//
// Parameters:
//   - list: returns the page of the listing that starts at an offset.
//   - ref: returns what identifies a row.
//   - keep: takes each page's rows, without the ones handed on before.
//
// Returns:
//   - error: the failure of list or keep, or of a listing that repeats itself.
func copyPages[Row any](
	list func(offset int) (catalog.Page[Row], error), ref func(row *Row) string, keep func(rows []Row) error,
) error {
	seen := map[string]struct{}{}
	repeated := false // Whether the page before had no new row.

	for offset := 0; ; {
		page, err := list(offset)
		if err != nil || len(page.Items) == 0 {
			return err
		}

		fresh := unseen(page.Items, ref, seen)
		if len(fresh) == 0 && repeated {
			return errRepeats
		}

		repeated = len(fresh) == 0

		err = keep(fresh)
		if err != nil {
			return err
		}

		offset += len(page.Items)
		if !repeated && page.Total != catalog.TotalUnknown && offset >= page.Total {
			return nil
		}
	}
}

// trackIdentity returns what tells a listed track from the others.
//
// A server may list many tracks without an ID, which it cannot play. Those are told apart by what else the
// server says of them. A track with an ID that cannot be played yet differs from the same track once it can.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - string: the Ref of a playable track, or the Ref of another with its artist, album, title, and numbers.
func trackIdentity(track *catalog.DatedTrack) string {
	if !track.Unplayable {
		return track.Track.Ref
	}

	return fmt.Sprintf("\x1f%s\x1f%s\x1f%s\x1f%s\x1f%s\x1f%d\x1f%d", track.Track.Ref, track.Track.Artist,
		track.Track.Album, track.Track.AlbumRef, track.Track.Title, track.Track.Disc, track.Track.Number)
}

// unseen returns the rows of a page that no page before it had, and remembers them.
//
// Parameters:
//   - rows: the page's rows.
//   - ref: returns what identifies a row.
//   - seen: has what identifies each row read so far. The rows of the page are added to it.
//
// Returns:
//   - []Row: the rows, in a new slice.
func unseen[Row any](rows []Row, ref func(row *Row) string, seen map[string]struct{}) []Row {
	fresh := make([]Row, 0, len(rows))

	for i := range rows {
		id := ref(&rows[i])
		if _, twice := seen[id]; twice {
			continue
		}

		seen[id] = struct{}{}

		fresh = append(fresh, rows[i])
	}

	return fresh
}
