// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package media

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
)

// PlayedAlbum is a listed album and the play count its server keeps, which the album orders
// gofi applies itself compare.
type PlayedAlbum struct {
	// Album is the listed album.
	Album Album
	// Plays is how many times the album was played, or 0 when the server does not say.
	Plays int
}

// AlbumSorts returns the album orders a server of every kind supports, in menu order: recently
// added, name, artist, year, most played and random. Subsonic servers, Jellyfin and Plex each
// list their albums in all six. So does an artist's album listing, which gofi sorts itself
// where the server does not.
//
// Returns:
//   - []AlbumSort: the orders, in a new slice.
func AlbumSorts() []AlbumSort {
	return []AlbumSort{
		SortAdded, SortName, SortArtist, SortYear, SortPlays,
		SortRandom,
	}
}

// AfterSample returns the page at any offset past 0 of a random listing. Such a listing holds one
// sample only, as [SortRandom] describes. It costs no request.
//
// Returns:
//   - Page[Album]: the empty page, whose total is unknown.
func AfterSample() Page[Album] {
	return Page[Album]{Items: []Album{}, Total: TotalUnknown}
}

// albumCompare returns how an album order compares two albums, for the album orders gofi
// applies itself. Names compare ignoring case, and then exactly. Each order ends with the
// albums' refs, so a page cut from the sorted list stays the same from one call to the next.
//
// Parameters:
//   - sort: the order, other than [SortRandom], which shuffles instead.
//
// Returns:
//   - func(a, b *PlayedAlbum) int: the comparison, negative when a comes first.
//   - error: [ErrUnsupportedSort] for the random order or a value that names no order.
func albumCompare(sort AlbumSort) (func(a, b *PlayedAlbum) int, error) {
	byTitle := func(a, b *PlayedAlbum) int {
		return cmp.Or(compareNames(a.Album.Title, b.Album.Title), strings.Compare(a.Album.Ref, b.Album.Ref))
	}

	switch sort {
	case SortAdded:
		return func(a, b *PlayedAlbum) int { return cmp.Or(b.Album.Added.Compare(a.Album.Added), byTitle(a, b)) }, nil
	case SortName:
		return func(a, b *PlayedAlbum) int {
			return cmp.Or(compareNames(a.Album.Title, b.Album.Title), compareNames(a.Album.Artist, b.Album.Artist),
				strings.Compare(a.Album.Ref, b.Album.Ref))
		}, nil
	case SortArtist:
		return func(a, b *PlayedAlbum) int {
			return cmp.Or(compareNames(a.Album.Artist, b.Album.Artist), byTitle(a, b))
		}, nil
	case SortYear:
		return func(a, b *PlayedAlbum) int {
			return cmp.Or(cmp.Compare(a.Album.Year, b.Album.Year), byTitle(a, b))
		}, nil
	case SortPlays:
		return func(a, b *PlayedAlbum) int { return cmp.Or(cmp.Compare(b.Plays, a.Plays), byTitle(a, b)) }, nil
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedSort, sort)
	}
}

// compareNames compares two names ignoring case and then exactly, so names that differ only
// in case still have one order.
//
// Parameters:
//   - a: the first name.
//   - b: the second name.
//
// Returns:
//   - int: negative when a comes first, positive when b does, 0 for the same name.
func compareNames(a, b string) int {
	return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
}

// PastSample reports whether query asks for a page past the one sample of a random listing,
// which [AfterSample] answers without a request.
//
// Parameters:
//   - query: the page, already checked.
//
// Returns:
//   - bool: whether the page lies past the sample.
func PastSample(query AlbumQuery) bool {
	return query.Sort == SortRandom && query.Offset > 0
}

// Sample returns the one page of a random listing, whose total is how many albums it holds.
//
// Parameters:
//   - albums: the sample.
//
// Returns:
//   - Page[Album]: the page.
func Sample(albums []Album) Page[Album] {
	return Page[Album]{Items: albums, Total: len(albums)}
}

// Shuffle puts items in a random order, in place.
//
// Parameters:
//   - items: the items.
func Shuffle[T any](items []T) {
	//nolint:gosec // A random album order needs no cryptographic randomness.
	rand.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
}

// SortedPage returns the page query asks for of an album listing a server sends whole and in
// its own order, such as an artist's albums. The page is in the order query.Sort names. It is a
// window of the sorted listing with its full count. For [SortRandom] it is one shuffled sample
// of up to query.Limit albums.
//
// Parameters:
//   - albums: the whole listing, which SortedPage reorders.
//   - query: the page, already checked, and not one past a random sample.
//
// Returns:
//   - Page[Album]: the albums, and how many the listing or the sample holds.
//   - error: [ErrUnsupportedSort] for a value that names no order.
func SortedPage(albums []PlayedAlbum, query AlbumQuery) (Page[Album], error) {
	order := make([]*PlayedAlbum, 0, len(albums))

	for i := range albums {
		order = append(order, &albums[i])
	}

	if query.Sort == SortRandom {
		Shuffle(order)

		return Sample(albumsOf(Window(order, 0, query.Limit))), nil
	}

	compare, err := albumCompare(query.Sort)
	if err != nil {
		return Page[Album]{}, err
	}

	slices.SortFunc(order, compare)

	return Page[Album]{
		Items: albumsOf(Window(order, query.Offset, query.Limit)), Total: len(order),
	}, nil
}

// albumsOf returns the listed albums of played albums, in order.
//
// Parameters:
//   - order: the albums with their play counts.
//
// Returns:
//   - []Album: the albums, in a new slice.
func albumsOf(order []*PlayedAlbum) []Album {
	return Convert(order, func(album **PlayedAlbum) Album { return (*album).Album })
}
