// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
)

// PlayedAlbum is a listed album and the play count its server keeps, which the album orders gofi
// applies itself compare.
type PlayedAlbum struct {
	// Album is the listed album.
	Album Album
	// Plays is how many times the album was played, or 0 when the server does not say.
	Plays int
}

// DatedPlaylist is a listed playlist and the dates its source keeps, which the playlist orders gofi
// applies itself compare.
type DatedPlaylist struct {
	// Created is when the playlist was created, or the zero time when the source does not say.
	Created time.Time
	// Changed is when the playlist last changed, or the zero time when the source does not say.
	Changed time.Time
	// Playlist is the listed playlist.
	Playlist Playlist
}

// AlbumSorts returns the album orders a server of every kind supports in menu order, which is
// recently added, name, artist, year, most played, and random.
//
// Subsonic servers, Jellyfin, and Plex each list their albums in all six. An artist's album listing
// comes in all six too, and gofi sorts it where the server does not.
//
// Returns:
//   - []AlbumSort: the orders, in a new slice.
func AlbumSorts() []AlbumSort {
	return []AlbumSort{
		SortAdded, SortName, SortArtist, SortYear, SortPlays,
		SortRandom,
	}
}

// AfterSample returns the page at any offset past 0 of a random listing. Such a listing is one
// sample only, as [SortRandom] describes, and costs no request.
//
// Returns:
//   - Page[Album]: the empty page, whose total is unknown.
func AfterSample() Page[Album] {
	return Page[Album]{Items: []Album{}, Total: TotalUnknown, Skipped: 0}
}

// albumCompare returns how an album order compares two albums, for the album orders gofi applies
// itself.
//
// Names compare by the key each sorts under. That is the source's sort title or else the name
// without a leading article. Case is ignored first and then breaks ties.
//
// An album missing what the order sorts by, such as a year, comes after the albums that have it,
// whichever way the order runs.
//
// Each order ends with the albums' titles and refs, so a page cut from the sorted list stays the
// same from one call to the next.
//
// Parameters:
//   - query: the order and whether it runs the other way. The order is never [SortRandom], which
//     shuffles instead.
//   - articles: the articles a name sorts without when its source gives no sort title.
//
// Returns:
//   - func(*PlayedAlbum, *PlayedAlbum) int: the comparison, which is negative when a comes first.
//   - error: [ErrUnsupportedSort] for the random order or a value that is no order.
func albumCompare(query AlbumQuery, articles Articles) (func(a, b *PlayedAlbum) int, error) {
	key, missing, err := albumKey(query.Sort, articles)
	if err != nil {
		return nil, err
	}

	if query.Reversed {
		key = turned(key)
	}

	return ordered(key, missing, func(first, second *PlayedAlbum) int {
		return cmp.Or(compareNames(first.Album.Title, second.Album.Title),
			strings.Compare(first.Album.Ref, second.Album.Ref))
	}), nil
}

// ordered returns a comparison by an order's key that keeps the entries missing its value last,
// whichever way the key runs, and breaks ties the same way both ways.
//
// Parameters:
//   - key: compares two entries by the order's value, in the direction the listing runs.
//   - missing: reports whether an entry lacks the order's value.
//   - tie: breaks the ties of key.
//
// Returns:
//   - func(T, T) int: the comparison, which is negative when a comes first.
func ordered[T any](key func(a, b T) int, missing func(T) bool, tie func(a, b T) int) func(a, b T) int {
	return func(first, second T) int {
		if lacksFirst, lacksSecond := missing(first), missing(second); lacksFirst != lacksSecond {
			if lacksFirst {
				return 1
			}

			return -1
		}

		return cmp.Or(key(first, second), tie(first, second))
	}
}

// turned returns a comparison that runs the other way.
//
// Parameters:
//   - key: the comparison.
//
// Returns:
//   - func(T, T) int: the comparison with its arguments swapped.
func turned[T any](key func(a, b T) int) func(a, b T) int {
	return func(first, second T) int { return key(second, first) }
}

// albumKey returns what an album order sorts by. The first function compares two albums the way the
// order runs first, and the second tells which albums lack the value it sorts by.
//
// Parameters:
//   - sort: the order, other than [SortRandom].
//   - articles: the articles a name sorts without when its source gives no sort title.
//
// Returns:
//   - func(*PlayedAlbum, *PlayedAlbum) int: the comparison of the order's value, which is negative when a
//     comes first.
//   - func(*PlayedAlbum) bool: whether an album lacks the value.
//   - error: [ErrUnsupportedSort] for the random order or a value that is no order.
func albumKey(sort AlbumSort, articles Articles) (func(a, b *PlayedAlbum) int, func(a *PlayedAlbum) bool, error) {
	title := func(a *PlayedAlbum) string { return articles.SortKey(a.Album.Title, a.Album.SortTitle) }
	artist := func(a *PlayedAlbum) string { return articles.SortKey(a.Album.Artist, "") }

	switch sort {
	case SortAdded:
		return func(a, b *PlayedAlbum) int { return b.Album.Added.Compare(a.Album.Added) },
			func(a *PlayedAlbum) bool { return a.Album.Added.IsZero() }, nil
	case SortName:
		return func(a, b *PlayedAlbum) int {
				return cmp.Or(compareNames(title(a), title(b)), compareNames(artist(a), artist(b)))
			},
			func(a *PlayedAlbum) bool { return a.Album.Title == "" }, nil
	case SortArtist:
		return func(a, b *PlayedAlbum) int { return compareNames(artist(a), artist(b)) },
			func(a *PlayedAlbum) bool { return a.Album.Artist == "" }, nil
	case SortYear:
		return func(a, b *PlayedAlbum) int { return cmp.Compare(a.Album.Year, b.Album.Year) },
			func(a *PlayedAlbum) bool { return a.Album.Year == 0 }, nil
	case SortPlays:
		return func(a, b *PlayedAlbum) int { return cmp.Compare(b.Plays, a.Plays) },
			func(*PlayedAlbum) bool { return false }, nil
	case SortGenre:
		return func(a, b *PlayedAlbum) int {
				return cmp.Or(compareNames(a.Album.Genre, b.Album.Genre), compareNames(artist(a), artist(b)))
			},
			func(a *PlayedAlbum) bool { return a.Album.Genre == "" }, nil
	case SortTracks:
		return func(a, b *PlayedAlbum) int { return cmp.Compare(b.Album.Tracks, a.Album.Tracks) },
			func(*PlayedAlbum) bool { return false }, nil
	case SortLength:
		return func(a, b *PlayedAlbum) int { return cmp.Compare(b.Album.Duration, a.Album.Duration) },
			func(a *PlayedAlbum) bool { return a.Album.Duration == 0 }, nil
	default:
		return nil, nil, fmt.Errorf("%w: %s", ErrUnsupportedSort, sort)
	}
}

// playlistCompare returns how a playlist order compares two playlists, for the orders gofi applies
// itself, either way.
//
// The dated and counted orders put the most recent or the largest first, which is their own way.
//
// A playlist whose source gives no date comes after every dated one, whichever way the order runs.
// Each order ends with the playlists' names and then their refs, so a page cut from the sorted list
// stays the same from one call to the next.
//
// Parameters:
//   - query: the order and whether it runs the other way. The order is never [PlaylistSourceOrder],
//     which keeps the source's own.
//
// Returns:
//   - func(*DatedPlaylist, *DatedPlaylist) int: the comparison, which is negative when a comes first.
//   - error: [ErrUnsupportedSort] for a value that is no order.
func playlistCompare(query *PlaylistQuery) (func(a, b *DatedPlaylist) int, error) {
	byName := func(a, b *DatedPlaylist) int { return compareNames(a.Playlist.Title, b.Playlist.Title) }
	byRef := func(a, b *DatedPlaylist) int { return strings.Compare(a.Playlist.Ref, b.Playlist.Ref) }
	dated := func(when func(*DatedPlaylist) time.Time) (func(a, b *DatedPlaylist) int, func(*DatedPlaylist) bool) {
		return func(a, b *DatedPlaylist) int { return when(b).Compare(when(a)) },
			func(list *DatedPlaylist) bool { return when(list).IsZero() }
	}

	key, missing := byName, func(*DatedPlaylist) bool { return false }
	tie := func(a, b *DatedPlaylist) int { return cmp.Or(byName(a, b), byRef(a, b)) }

	switch query.Sort {
	case PlaylistAdded:
		key, missing = dated(func(list *DatedPlaylist) time.Time { return list.Created })
	case PlaylistName:
		tie = byRef
	case PlaylistChanged:
		key, missing = dated(func(list *DatedPlaylist) time.Time { return list.Changed })
	case PlaylistTracks:
		key = func(a, b *DatedPlaylist) int { return cmp.Compare(b.Playlist.Count, a.Playlist.Count) }
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedSort, query.Sort)
	}

	if query.Reversed {
		key = turned(key)
	}

	return ordered(key, missing, tie), nil
}

// SortGenres returns genre names without repeats in the order a genre menu lists them, which is by
// name ignoring case and then exactly.
//
// Parameters:
//   - names: the names, which SortGenres reorders.
//
// Returns:
//   - []string: the names, sorted and without repeats.
func SortGenres(names []string) []string {
	slices.SortFunc(names, compareNames)

	return slices.Compact(names)
}

// compareNames compares two names ignoring case and then exactly, so names that differ only in case
// still have one order.
//
// Parameters:
//   - a: the first name.
//   - b: the second name.
//
// Returns:
//   - int: negative when a comes first, positive when b does, or 0 for the same name.
func compareNames(a, b string) int {
	return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
}

// PastSample reports whether query asks for a page past the one sample of a random listing, which
// [AfterSample] answers without a request.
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
	return Page[Album]{Items: albums, Total: len(albums), Skipped: 0}
}

// SortPlaylists returns the playlists of a listing a source sends whole, in a query's order, either
// way.
//
// [PlaylistSourceOrder] keeps the order the source sent them in.
//
// Parameters:
//   - lists: the whole listing, in the source's order.
//   - query: the order and whether it runs the other way, without its page being read.
//
// Returns:
//   - []Playlist: the playlists, in a new slice.
//   - error: [ErrUnsupportedSort] for a value that is no order.
func SortPlaylists(lists []DatedPlaylist, query PlaylistQuery) ([]Playlist, error) {
	order := make([]*DatedPlaylist, 0, len(lists))

	for i := range lists {
		order = append(order, &lists[i])
	}

	if query.Sort != PlaylistSourceOrder {
		compare, err := playlistCompare(&query)
		if err != nil {
			return nil, err
		}

		slices.SortFunc(order, compare)
	}

	return Convert(order, func(list **DatedPlaylist) Playlist { return (*list).Playlist }), nil
}

// SortedPage returns one page of an album listing a server sends whole and in its own order, such
// as an artist's albums.
//
// The page is a window of the listing in the query's order, or the other way when the query
// reverses it, with the listing's full count. For [SortRandom] it is one shuffled sample of up to
// the query's limit of albums.
//
// Parameters:
//   - albums: the whole listing, which SortedPage reorders.
//   - query: the page, already checked, and not one past a random sample.
//   - articles: the articles a name sorts without when its server gives no sort title.
//
// Returns:
//   - Page[Album]: the albums, and how many are in the listing or the sample.
//   - error: [ErrUnsupportedSort] for a value that is no order.
func SortedPage(albums []PlayedAlbum, query AlbumQuery, articles Articles) (Page[Album], error) {
	order := make([]*PlayedAlbum, 0, len(albums))

	for i := range albums {
		order = append(order, &albums[i])
	}

	if query.Sort == SortRandom {
		rand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })

		return Sample(albumsOf(PageItems(order, 0, query.Limit))), nil
	}

	compare, err := albumCompare(query, articles)
	if err != nil {
		return Page[Album]{}, err
	}

	slices.SortFunc(order, compare)

	return Page[Album]{
		Items: albumsOf(PageItems(order, query.Offset, query.Limit)), Total: len(order), Skipped: 0,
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
