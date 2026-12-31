// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"context"
	"time"
)

// Page is one page of a listing, such as a page of a source's albums.
type Page[T any] struct {
	// Items are the page's entries in listing order. Together with the skipped ones, they are fewer
	// than the query asked for only at the end of the listing.
	Items []T
	// Total is how many entries the whole listing holds, or [TotalUnknown] when the source does not
	// say. It counts the skipped entries too.
	Total int
	// Skipped is how many of the entries the page covers the source left out of it, such as tracks it
	// cannot play. The offset of the next page counts them.
	Skipped int
}

// DatedTrack is a listed track with what a copy of the source's track listing stores to sort by.
// That is when its source added it and the name the source sorts it under.
//
// A [Track] has neither, since the queue and the playlists store whole tracks and never sort by
// them.
type DatedTrack struct {
	// Added is when the source added the track, or the zero time when the source does not say.
	Added time.Time
	// SortTitle is the name the source sorts the track under, or "" when it gives none.
	SortTitle string
	// Track is the listed track.
	Track Track
	// Unplayable is whether the source lists the track but cannot play it, such as one without a file.
	Unplayable bool
}

// collectMost is the most entries [Collect] reads of one listing, as many as a playlist of gofi's
// own holds.
const collectMost = 100_000

// Covered returns how many entries of the listing the page covers, with the skipped ones. The next page
// starts that many further on, and a page that covers fewer than its query asked for ends the listing.
//
// Returns:
//   - int: the entries.
func (p Page[T]) Covered() int {
	return len(p.Items) + p.Skipped
}

// Collect reads a whole listing one page at a time, from its first entry.
//
// It stops at a page that covers fewer entries than size, because that ends the listing, or once it
// has read the total a page gives. A page whose source does not count the listing, or counts it as
// 0, ends it only by being short. It reads at most 100,000 entries, which stops a source that keeps
// sending full pages.
//
// Parameters:
//   - ctx: bounds the reads.
//   - size: the most entries one page holds, at least 1.
//   - read: reads the page that starts after offset entries.
//
// Returns:
//   - []T: the entries in listing order, at most 100,000.
//   - error: the first failed read's error.
func Collect[T any](
	ctx context.Context, size int, read func(ctx context.Context, offset int) (Page[T], error),
) ([]T, error) {
	var all []T

	for offset := 0; offset < collectMost; {
		page, err := read(ctx, offset)
		if err != nil {
			return nil, err
		}

		all = append(all, page.Items...)

		offset += page.Covered()

		if page.Covered() < max(size, 1) || (page.Total > 0 && offset >= page.Total) {
			break
		}
	}

	return all[:min(len(all), collectMost)], nil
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

// PlayablePage converts a page of a server's tracks to the ones the server can play, and counts the
// rest as skipped.
//
// Parameters:
//   - listed: the page as the server sent it.
//   - convert: turns one track into a [Track], and reports whether it can be played.
//
// Returns:
//   - Page[Track]: the playable tracks, with the listing's total.
func PlayablePage[From any](listed Page[From], convert func(*From) (Track, bool)) Page[Track] {
	tracks := Playable(listed.Items, convert)

	return Page[Track]{
		Items: tracks, Total: listed.Total, Skipped: listed.Skipped + len(listed.Items) - len(tracks),
	}
}

// Dated converts every track in order, each with when the server added it and the title the server sorts
// it under. It marks the ones the server cannot play.
//
// Parameters:
//   - items: the tracks as the server sent them.
//   - convert: turns one track into a [Track], and reports whether it can be played.
//   - added: returns when the server added one track, or the zero time when it does not say.
//   - sortTitle: returns the title the server sorts one track under, or "" when it gives none.
//
// Returns:
//   - []DatedTrack: the tracks, in a new slice.
func Dated[From any](
	items []From, convert func(*From) (Track, bool), added func(*From) time.Time, sortTitle func(*From) string,
) []DatedTrack {
	return Convert(items, func(item *From) DatedTrack {
		track, ok := convert(item)

		return DatedTrack{Added: added(item), SortTitle: sortTitle(item), Track: track, Unplayable: !ok}
	})
}

// PageItems returns the items one page of a whole listing holds, such as a page of the list a
// server sends all at once, whose bounds callers check first.
//
// Parameters:
//   - items: the whole listing.
//   - offset: how many items come before the page, at least 0.
//   - limit: the most items the page has, at least 0.
//
// Returns:
//   - []T: the page's items, or none when offset lies at or past the end.
func PageItems[T any](items []T, offset, limit int) []T {
	from := min(offset, len(items))

	return items[from : from+min(limit, len(items)-from)]
}
