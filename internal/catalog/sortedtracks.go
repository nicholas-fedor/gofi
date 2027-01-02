// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"cmp"
	"slices"
	"strings"
)

// SortedTracks returns one page of a track listing read whole, such as a source's favorite tracks,
// in the query's order. It runs the other way when the query reverses it. It is a window of the
// sorted listing with its full count.
//
// Names compare by the key each sorts under, ignoring case and then exactly.
//
// A track missing what the order sorts by comes after the tracks that have it, whichever way the
// order runs. By artist or by album, each album's tracks keep their disc and number order either
// way.
//
// Ties break by title and then by ref. A page then stays the same from one call to the next.
//
// Parameters:
//   - tracks: the whole listing, each with when it was added and its sort title, if any.
//   - query: the page, already checked.
//   - articles: the articles a name sorts without when it has no sort title.
//
// Returns:
//   - Page[Track]: the tracks, and how many are in the listing.
func SortedTracks(tracks []DatedTrack, query TrackQuery, articles Articles) Page[Track] {
	order := make([]*DatedTrack, 0, len(tracks))

	for i := range tracks {
		order = append(order, &tracks[i])
	}

	key, after, missing := trackKey(query.Sort, articles)
	if query.Reversed {
		key = turned(key)
	}

	title := func(t *DatedTrack) string { return articles.SortKey(t.Track.Title, t.SortTitle) }

	slices.SortFunc(order, ordered(key, missing, func(a, b *DatedTrack) int {
		return cmp.Or(after(a, b), compareNames(title(a), title(b)), strings.Compare(a.Track.Ref, b.Track.Ref))
	}))

	return Page[Track]{
		Items: Convert(PageItems(order, query.Offset, query.Limit), func(t **DatedTrack) Track { return (*t).Track }),
		Total: len(order), Skipped: 0,
	}
}

// trackKey returns what a track order sorts by. It gives how the order compares two tracks the way
// it runs first, what orders the tracks it finds equal whichever way it runs, and which tracks lack
// the value it sorts by.
//
// Parameters:
//   - sort: the order. A value that is no order sorts by artist.
//   - articles: the articles a name sorts without.
//
// Returns:
//   - key: the comparison of the order's value, which is negative when a comes first.
//   - tie: the comparison of the tracks the order finds equal.
//   - missing: whether a track lacks the value.
//
//nolint:nonamedreturns // Same-type returns need names.
func trackKey(
	sort TrackSort, articles Articles,
) (key, tie func(a, b *DatedTrack) int, missing func(a *DatedTrack) bool) {
	title := func(t *DatedTrack) string { return articles.SortKey(t.Track.Title, t.SortTitle) }
	artist := func(t *DatedTrack) string { return articles.SortKey(t.Track.Artist, "") }
	album := func(t *DatedTrack) string { return articles.SortKey(t.Track.Album, "") }
	discs := func(a, b *DatedTrack) int {
		return cmp.Or(cmp.Compare(a.Track.Disc, b.Track.Disc), cmp.Compare(a.Track.Number, b.Track.Number))
	}
	none := func(_, _ *DatedTrack) int { return 0 }

	switch sort {
	case TrackTitle:
		return func(a, b *DatedTrack) int { return compareNames(title(a), title(b)) }, none,
			func(t *DatedTrack) bool { return t.Track.Title == "" }
	case TrackAlbum:
		return func(a, b *DatedTrack) int { return compareNames(album(a), album(b)) }, discs,
			func(t *DatedTrack) bool { return t.Track.Album == "" }
	case TrackAdded:
		return func(a, b *DatedTrack) int { return b.Added.Compare(a.Added) }, none,
			func(t *DatedTrack) bool { return t.Added.IsZero() }
	case TrackLength:
		return func(a, b *DatedTrack) int { return cmp.Compare(a.Track.Duration, b.Track.Duration) }, none,
			func(t *DatedTrack) bool { return t.Track.Duration == 0 }
	default:
		return func(a, b *DatedTrack) int { return compareNames(artist(a), artist(b)) },
			func(a, b *DatedTrack) int { return cmp.Or(compareNames(album(a), album(b)), discs(a, b)) },
			func(t *DatedTrack) bool { return t.Track.Artist == "" }
	}
}
