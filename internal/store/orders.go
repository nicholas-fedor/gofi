// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// orderTerms are the ORDER BY terms of an order, run its own way and the other way.
type orderTerms struct {
	// forward lists the rows the order's own way.
	forward string
	// backward lists the rows the other way.
	backward string
}

// The ORDER BY terms of the artist orders, over a table of albums aliased a and grouped by artist,
// with the artist's name in who, the key it sorts under in who_key, and the album's change time in
// added. Each ends with the key ignoring ASCII case, and then the exact key and name, so every page
// of a listing is stable.
const (
	// artistNameOrder sorts artists by name from A to Z.
	artistNameOrder = "a.who_key COLLATE NOCASE, a.who_key, a.who"
	// artistNameReversed sorts artists by name from Z to A.
	artistNameReversed = "a.who_key COLLATE NOCASE DESC, a.who_key DESC, a.who DESC"
	// artistAlbumsOrder sorts the artists with the most albums first.
	artistAlbumsOrder = "COUNT(*) DESC, " + artistNameOrder
	// artistAlbumsReversed sorts the artists with the fewest albums first.
	artistAlbumsReversed = "COUNT(*), " + artistNameOrder
	// artistAddedOrder sorts artists by their latest album, newest first.
	artistAddedOrder = "MAX(a.added) DESC, " + artistNameOrder
	// artistAddedReversed sorts artists by their latest album, oldest first, with those whose
	// albums have no time last.
	artistAddedReversed = "MAX(a.added) = 0, MAX(a.added), " + artistNameOrder
)

// The ORDER BY terms of the track orders, over a table of tracks aliased t with the columns artist,
// album, title, their keys artist_key, album_key, and title_key, disc_no, track_no, duration_ms,
// mtime, and path. Each ends with the path, so every page of a listing is stable.
//
// A name sorts by its key ignoring ASCII case, and then by the exact key and name. A track missing
// what an order sorts by comes after the tracks that have it, whichever way the order runs.
const (
	// trackOrder sorts tracks by their own artist, the one the Tracks view shows, and then by
	// album, with the tracks without an artist last.
	//
	// Disc and track number follow, as in the tracks_listing index, so the tracks of an artist's
	// album stay in their order.
	trackOrder = "t.artist = '', t.artist_key COLLATE NOCASE, t.artist_key, t.artist, t.album_key COLLATE NOCASE, " +
		"t.album_key, t.album, t.disc_no, t.track_no, t.path"
	// trackArtistReversed sorts tracks by their own artist from Z to A, each artist's albums and
	// tracks in their order.
	trackArtistReversed = "t.artist = '', t.artist_key COLLATE NOCASE DESC, t.artist_key DESC, t.artist DESC, " +
		"t.album_key COLLATE NOCASE, t.album_key, t.album, t.disc_no, t.track_no, t.path"
	// trackTitleOrder sorts tracks by title from A to Z.
	trackTitleOrder = "t.title = '', t.title_key COLLATE NOCASE, t.title_key, t.title, t.path"
	// trackTitleReversed sorts tracks by title from Z to A.
	trackTitleReversed = "t.title = '', t.title_key COLLATE NOCASE DESC, t.title_key DESC, t.title DESC, t.path"
	// trackAlbumOrder sorts tracks by album from A to Z, each album's tracks by disc and number.
	trackAlbumOrder = "t.album = '', t.album_key COLLATE NOCASE, t.album_key, t.album, t.disc_no, t.track_no, " +
		"t.path"
	// trackAlbumReversed sorts tracks by album from Z to A, each album's tracks by disc and number.
	trackAlbumReversed = "t.album = '', t.album_key COLLATE NOCASE DESC, t.album_key DESC, t.album DESC, " +
		"t.disc_no, t.track_no, t.path"
	// trackAddedOrder sorts tracks by the time in mtime, newest first, with those without one last.
	// That time is when a local file last changed, or when a server added a track.
	trackAddedOrder = "t.mtime DESC, t.path"
	// trackAddedReversed sorts tracks by the time in mtime, oldest first, with those without one
	// last.
	trackAddedReversed = "t.mtime = 0, t.mtime, t.path"
	// trackLengthOrder sorts tracks by length, shortest first, with those of no known length last.
	trackLengthOrder = "t.duration_ms = 0, t.duration_ms, t.path"
	// trackLengthReversed sorts tracks by length, longest first, with those of no known length
	// last.
	trackLengthReversed = "t.duration_ms = 0, t.duration_ms DESC, t.path"
)

// The ORDER BY terms of the album orders, over a table of albums aliased a with the columns who,
// album, their keys who_key and album_key, year, genre, tracks, duration_ms, and added. Each ends
// with the artist order below, so every page of a listing is stable. A name sorts by its key
// ignoring ASCII case, and then by the exact key and name.
//
// A genre compares ignoring ASCII case, and then exactly. An album missing what an order sorts by
// comes after the albums that have it.
const (
	// artistOrder lists the albums by artist and then title, with those without an artist last.
	artistOrder = "a.who = '', a.who_key COLLATE NOCASE, a.album_key COLLATE NOCASE, a.who_key, a.album_key, " +
		"a.who, a.album"
	// addedOrder lists the albums with the latest change to any of their files first.
	addedOrder = "a.added DESC, " + artistOrder
	// nameOrder lists the albums by title, with those without a title last.
	nameOrder = "a.album = '', a.album_key COLLATE NOCASE, a.album_key, a.album, " + artistOrder
	// yearOrder lists the albums by the latest year of their tracks, which is the year an album
	// has, the oldest first and then by title. Albums without a year have year 0, and come last.
	yearOrder = "a.year = 0, a.year, " + nameOrder
	// genreOrder lists the albums by genre from A to Z, each genre's by artist and title, with
	// those without a genre last.
	genreOrder = "a.genre = '', a.genre COLLATE NOCASE, a.genre, " + artistOrder
	// tracksOrder lists the albums with the most tracks first.
	tracksOrder = "a.tracks DESC, " + artistOrder
	// lengthOrder lists the longest albums first, with those of no known length last.
	lengthOrder = "a.duration_ms = 0, a.duration_ms DESC, " + artistOrder
)

// The ORDER BY terms of the album orders run the other way. The albums missing what an order sorts
// by still come last, and ties still break by artist and title A to Z.
const (
	// artistReversed lists the albums by artist from Z to A, each artist's albums by title.
	artistReversed = "a.who = '', a.who_key COLLATE NOCASE DESC, a.who_key DESC, a.who DESC, " +
		"a.album_key COLLATE NOCASE, a.album_key, a.album"
	// addedReversed lists the albums with the earliest latest change to their files first.
	addedReversed = "a.added = 0, a.added, " + artistOrder
	// nameReversed lists the albums by title from Z to A.
	nameReversed = "a.album = '', a.album_key COLLATE NOCASE DESC, a.album_key DESC, a.album DESC, " + artistOrder
	// yearReversed lists the albums by year, the newest first, and then by title.
	yearReversed = "a.year = 0, a.year DESC, " + nameOrder
	// genreReversed lists the albums by genre from Z to A.
	genreReversed = "a.genre = '', a.genre COLLATE NOCASE DESC, a.genre DESC, " + artistOrder
	// tracksReversed lists the albums with the fewest tracks first.
	tracksReversed = "a.tracks, " + artistOrder
	// lengthReversed lists the shortest albums first, with those of no known length last.
	lengthReversed = "a.duration_ms = 0, a.duration_ms, " + artistOrder
)

// AlbumOrders returns the album orders [AlbumOrderBy] has terms for, in menu order.
//
// They are recently added, name, artist, year, genre, tracks, and length, and each runs both ways.
// A stored listing keeps no play counts, so [catalog.SortPlays] is not among them, nor is
// [catalog.SortRandom].
//
// Returns:
//   - []catalog.AlbumSort: the orders, in a new slice.
func AlbumOrders() []catalog.AlbumSort {
	return []catalog.AlbumSort{
		catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear, catalog.SortGenre,
		catalog.SortTracks, catalog.SortLength,
	}
}

// AlbumOrderBy returns the ORDER BY terms that list albums in a query's order, either way,
// grouped by the artist they are filed under, aliased who, and their title.
//
// Parameters:
//   - query: the listing, whose order and direction are read.
//
// Returns:
//   - string: the terms.
//   - error: [catalog.ErrUnsupportedSort] for an order a stored listing does not support.
func AlbumOrderBy(query *catalog.AlbumQuery) (string, error) {
	var terms orderTerms

	switch query.Sort {
	case catalog.SortAdded:
		terms = orderTerms{forward: addedOrder, backward: addedReversed}
	case catalog.SortName:
		terms = orderTerms{forward: nameOrder, backward: nameReversed}
	case catalog.SortArtist:
		terms = orderTerms{forward: artistOrder, backward: artistReversed}
	case catalog.SortYear:
		terms = orderTerms{forward: yearOrder, backward: yearReversed}
	case catalog.SortGenre:
		terms = orderTerms{forward: genreOrder, backward: genreReversed}
	case catalog.SortTracks:
		terms = orderTerms{forward: tracksOrder, backward: tracksReversed}
	case catalog.SortLength:
		terms = orderTerms{forward: lengthOrder, backward: lengthReversed}
	default:
		return "", fmt.Errorf("%w: the listing has no %s order", catalog.ErrUnsupportedSort, query.Sort)
	}

	if query.Reversed {
		return terms.backward, nil
	}

	return terms.forward, nil
}

// TrackOrderBy returns the ORDER BY terms that list tracks in a query's order, either way.
//
// Parameters:
//   - query: the listing, whose order and direction are read, already checked.
//
// Returns:
//   - string: the terms.
func TrackOrderBy(query *catalog.TrackQuery) string {
	var terms orderTerms

	switch query.Sort {
	case catalog.TrackTitle:
		terms = orderTerms{forward: trackTitleOrder, backward: trackTitleReversed}
	case catalog.TrackAlbum:
		terms = orderTerms{forward: trackAlbumOrder, backward: trackAlbumReversed}
	case catalog.TrackAdded:
		terms = orderTerms{forward: trackAddedOrder, backward: trackAddedReversed}
	case catalog.TrackLength:
		terms = orderTerms{forward: trackLengthOrder, backward: trackLengthReversed}
	default:
		terms = orderTerms{forward: trackOrder, backward: trackArtistReversed}
	}

	if query.Reversed {
		return terms.backward
	}

	return terms.forward
}

// ArtistOrderBy returns the ORDER BY terms that list artists in a query's order, either way.
//
// Parameters:
//   - query: the listing, whose order and direction are read, already checked.
//
// Returns:
//   - string: the terms.
func ArtistOrderBy(query *catalog.ArtistQuery) string {
	var terms orderTerms

	switch query.Sort {
	case catalog.ArtistAlbums:
		terms = orderTerms{forward: artistAlbumsOrder, backward: artistAlbumsReversed}
	case catalog.ArtistAdded:
		terms = orderTerms{forward: artistAddedOrder, backward: artistAddedReversed}
	default:
		terms = orderTerms{forward: artistNameOrder, backward: artistNameReversed}
	}

	if query.Reversed {
		return terms.backward
	}

	return terms.forward
}
