// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package media

import (
	"fmt"
	"slices"
)

// CheckAlbumQuery refuses an album page that starts before the first album or holds none. It
// refuses an order outside [AlbumSorts] too. Neither then costs a request.
//
// Parameters:
//   - query: the page.
//
// Returns:
//   - error: [ErrBadAlbumQuery], [ErrUnsupportedSort], or nil.
func CheckAlbumQuery(query AlbumQuery) error {
	if query.Offset < 0 || query.Limit < 1 {
		return fmt.Errorf("%w: offset %d, limit %d", ErrBadAlbumQuery, query.Offset, query.Limit)
	}

	if !slices.Contains(AlbumSorts(), query.Sort) {
		return fmt.Errorf("%w: %s", ErrUnsupportedSort, query.Sort)
	}

	return nil
}

// CheckListQuery refuses a listing page that starts before the first entry or holds none.
//
// Parameters:
//   - query: the page.
//
// Returns:
//   - error: [ErrBadListQuery], or nil.
func CheckListQuery(query ListQuery) error {
	if query.Offset < 0 || query.Limit < 1 {
		return fmt.Errorf("%w: offset %d, limit %d", ErrBadListQuery, query.Offset, query.Limit)
	}

	return nil
}

// Convert converts every item, in order.
//
// Parameters:
//   - items: the items as the server sent them.
//   - convert: turns one item into its counterpart.
//
// Returns:
//   - []To: the converted items, in a new slice.
func Convert[From, To any](items []From, convert func(*From) To) []To {
	converted := make([]To, 0, len(items))

	for i := range items {
		converted = append(converted, convert(&items[i]))
	}

	return converted
}

// Playable converts the tracks the server can play in order, and leaves out the rest.
//
// Parameters:
//   - items: the tracks as the server sent them.
//   - convert: turns one track into a [Track], and reports whether it can be played.
//
// Returns:
//   - []Track: the playable tracks, in a new slice.
func Playable[From any](items []From, convert func(*From) (Track, bool)) []Track {
	tracks := make([]Track, 0, len(items))

	for i := range items {
		track, ok := convert(&items[i])
		if ok {
			tracks = append(tracks, track)
		}
	}

	return tracks
}

// Window returns the part of a whole listing that one page holds, such as a page of the list a
// server sends all at once. Callers check the bounds first.
//
// Parameters:
//   - items: the whole listing.
//   - offset: how many items come before the page, at least 0.
//   - limit: the most items the page holds, at least 0.
//
// Returns:
//   - []T: the page's items, none when offset lies at or past the end.
func Window[T any](items []T, offset, limit int) []T {
	from := min(offset, len(items))

	return items[from : from+min(limit, len(items)-from)]
}
