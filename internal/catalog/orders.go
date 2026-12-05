// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import "strconv"

// AlbumSort is an order of an album listing, which [AlbumQuery.Sort] selects. Each source
// lists the orders it supports, and its album listing refuses the others with
// [ErrUnsupportedSort]. Gofi sorts albums itself for the local catalog and for an artist's album
// listing that a server sends whole. There every tie is broken the same way on every page, so
// pages never repeat or skip an album. Where a server sorts them, ties fall to the server's own
// tiebreak. They fall to the album name where gofi asks the server for one. [SortRandom] pages
// as it describes.
type AlbumSort int

// ArtistSort is the order of an artist listing. The zero value is [ArtistName].
type ArtistSort int

// TrackSort is the order of a track listing. The zero value is [TrackArtist].
type TrackSort int

// PlaylistSort is an order of a playlist listing, which [PlaylistQuery.Sort] selects.
//
// Each source offers the orders it lists its playlists in, its default first, and its listing
// refuses the others with [ErrUnsupportedSort]. Where a source sends its playlists whole, gofi
// sorts them itself, and ties fall to the playlists' names and then their refs. Where a server
// sorts them, ties fall to the server's own tiebreak. The zero value names no order.
type PlaylistSort int

// The album orders.
const (
	// SortAdded lists the most recently added albums first. It is the zero value, so a query
	// that names no order gets it. Every source supports it.
	SortAdded AlbumSort = iota
	// SortName lists albums by title, A to Z.
	SortName
	// SortArtist lists albums by album artist, A to Z, and each artist's albums by title.
	SortArtist
	// SortYear lists albums by release year with the oldest first, the order of a discography.
	// Albums of the same year follow by title where gofi sorts them or asks the server to. Where
	// gofi sorts albums itself, albums without a year come last. A server places such albums by its
	// own rules.
	SortYear
	// SortPlays lists the most played albums first, by the play counts the source keeps. A
	// source without play counts does not support it.
	SortPlays
	// SortRandom lists albums in a random order. Servers shuffle again on every request, so the
	// pages of one listing would repeat some albums and skip others. A random listing therefore
	// holds one sample. The page at offset 0 holds up to [AlbumQuery.Limit] albums, with
	// [Page.Total] set to how many it holds. A page at any later offset is empty, with a Total of
	// [TotalUnknown]. Asking for the page at offset 0 again draws a new sample, such as after a
	// cache refresh.
	SortRandom
	// SortGenre lists albums by genre, A to Z, and the albums of a genre by album artist and title.
	// Albums without a genre come last.
	SortGenre
	// SortTracks lists the albums with the most tracks first.
	SortTracks
	// SortLength lists the longest albums first. Albums of no known length come last.
	SortLength
)

// Artist orders, in menu order.
const (
	// ArtistName lists artists by name, A to Z. It is the zero value, so a query that names no
	// order lists by name.
	ArtistName ArtistSort = iota
	// ArtistAlbums lists the artists with the most albums first.
	ArtistAlbums
	// ArtistAdded lists the most recently added artists first.
	ArtistAdded
)

// Track orders, in menu order.
const (
	// TrackArtist lists tracks by artist, then by album, disc and track number. It is the zero value,
	// so a query that names no order lists by artist.
	TrackArtist TrackSort = iota
	// TrackTitle lists tracks by title, A to Z.
	TrackTitle
	// TrackAlbum lists tracks by album, A to Z, each album's tracks by disc and track number.
	TrackAlbum
	// TrackAdded lists the most recently added tracks first.
	TrackAdded
	// TrackLength lists the shortest tracks first.
	TrackLength
)

// The playlist orders.
const (
	// PlaylistSourceOrder lists the playlists in the order the source keeps them.
	//
	// No source documents that order. A source that offers no order lists in it alone.
	PlaylistSourceOrder PlaylistSort = iota + 1
	// PlaylistAdded lists the most recently added playlists first.
	PlaylistAdded
	// PlaylistName lists playlists by name, A to Z.
	PlaylistName
	// PlaylistChanged lists the most recently changed playlists first.
	PlaylistChanged
	// PlaylistTracks lists the playlists that hold the most tracks first.
	//
	// A YouTube playlist's videos count as its tracks.
	PlaylistTracks
)

// albumSortNames names each album order, at the order's place.
var albumSortNames = [...]string{
	SortAdded: "added", SortName: "name", SortArtist: "artist", SortYear: "year", SortPlays: "plays",
	SortRandom: "random", SortGenre: "genre", SortTracks: "tracks", SortLength: "length",
}

// String names the order, such as added or year.
//
// Returns:
//   - string: the name, or AlbumSort(n) for a value that names no order.
func (s AlbumSort) String() string {
	if !s.named() {
		return "AlbumSort(" + strconv.Itoa(int(s)) + ")"
	}

	return albumSortNames[s]
}

// String names the order, such as name or albums.
//
// Returns:
//   - string: the name, or ArtistSort(n) for a value that names no order.
func (s ArtistSort) String() string {
	switch s {
	case ArtistName:
		return "name"
	case ArtistAlbums:
		return "albums"
	case ArtistAdded:
		return "added"
	default:
		return "ArtistSort(" + strconv.Itoa(int(s)) + ")"
	}
}

// String names the order, such as added or tracks.
//
// Returns:
//   - string: the name, or PlaylistSort(n) for a value that names no order.
func (s PlaylistSort) String() string {
	switch s {
	case PlaylistSourceOrder:
		return "source"
	case PlaylistAdded:
		return "added"
	case PlaylistName:
		return "name"
	case PlaylistChanged:
		return "changed"
	case PlaylistTracks:
		return "tracks"
	default:
		return "PlaylistSort(" + strconv.Itoa(int(s)) + ")"
	}
}

// String names the order, such as artist or length.
//
// Returns:
//   - string: the name, or TrackSort(n) for a value that names no order.
func (s TrackSort) String() string {
	switch s {
	case TrackArtist:
		return "artist"
	case TrackTitle:
		return "title"
	case TrackAlbum:
		return "album"
	case TrackAdded:
		return "added"
	case TrackLength:
		return "length"
	default:
		return "TrackSort(" + strconv.Itoa(int(s)) + ")"
	}
}

// ArtistSorts returns every artist order, in menu order: name, albums and recently added.
//
// Returns:
//   - []ArtistSort: the orders, in a new slice.
func ArtistSorts() []ArtistSort {
	return []ArtistSort{ArtistName, ArtistAlbums, ArtistAdded}
}

// TrackSorts returns every track order, in menu order: artist, title, album, recently added and
// length.
//
// Returns:
//   - []TrackSort: the orders, in a new slice.
func TrackSorts() []TrackSort {
	return []TrackSort{TrackArtist, TrackTitle, TrackAlbum, TrackAdded, TrackLength}
}

// named reports whether the value names an album order.
//
// Returns:
//   - bool: whether it does.
func (s AlbumSort) named() bool {
	return s >= SortAdded && int(s) < len(albumSortNames)
}
