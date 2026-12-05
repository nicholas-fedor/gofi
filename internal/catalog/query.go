// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
)

// ListQuery selects one page of a listing, such as a source's artists.
type ListQuery struct {
	// Offset is how many entries of the listing come before the page.
	Offset int
	// Limit is the most entries the page holds.
	Limit int
}

// AlbumQuery selects one page of a source's albums.
type AlbumQuery struct {
	// Artist is the Ref of the artist whose albums to list, or "" for every album.
	Artist string
	// Genre is the genre whose albums to list, as the source's genre list names it, or "" for
	// every genre.
	Genre string
	// Decade is the first year of the decade whose albums to list, such as 1990, or 0 for every
	// year.
	Decade int
	// Offset is how many albums of the listing come before the page.
	Offset int
	// Limit is the most albums the page holds.
	Limit int
	// Sort is the order of the listing. The zero value, [SortAdded], lists the most recently
	// added albums first.
	Sort AlbumSort
	// Reversed runs the order the other way: the oldest added first, names from Z to A, the
	// newest year first, or the least played first. Albums missing what the order sorts by still
	// come last. A random order never runs the other way.
	Reversed bool
}

// TrackQuery selects one page of a source's tracks.
type TrackQuery struct {
	// Offset is how many tracks of the listing come before the page.
	Offset int
	// Limit is the most tracks the page holds.
	Limit int
	// Sort is the order of the listing. The zero value, [TrackArtist], lists the tracks by artist.
	Sort TrackSort
	// Reversed runs the order the other way: names from Z to A, the oldest added first, or the
	// longest first. Tracks missing what the order sorts by still come last.
	Reversed bool
}

// PlaylistQuery selects one page of a source's playlists in an order.
//
// It is a query of its own, apart from [ListQuery], because the artist, track, favorite and play
// listings that take a ListQuery have no order to choose.
type PlaylistQuery struct {
	// Offset is how many playlists of the listing come before the page.
	Offset int
	// Limit is the most playlists the page holds.
	Limit int
	// Sort is the order of the listing, one of those the source offers.
	Sort PlaylistSort
}

// Page is one page of a listing, such as a page of a source's albums.
type Page[T any] struct {
	// Items are the page's entries in listing order. A page holds fewer than its query asked for
	// only at the end of the listing.
	Items []T
	// Total is how many entries the whole listing holds, or [TotalUnknown] when the source does
	// not say.
	Total int
}

// AlbumSort is an order of an album listing, which [AlbumQuery.Sort] selects. Each source
// lists the orders it supports, and its album listing refuses the others with
// [ErrUnsupportedSort]. Gofi sorts albums itself for the local catalog and for an artist's album
// listing that a server sends whole. There every tie is broken the same way on every page, so
// pages never repeat or skip an album. Where a server sorts them, ties fall to the server's own
// tiebreak. They fall to the album name where gofi asks the server for one. [SortRandom] pages
// as it describes.
type AlbumSort int

// TrackSort is the order of a track listing. The zero value is [TrackArtist].
type TrackSort int

// PlaylistSort is an order of a playlist listing, which [PlaylistQuery.Sort] selects.
//
// Each source offers the orders it lists its playlists in, its default first, and its listing
// refuses the others with [ErrUnsupportedSort]. Where a source sends its playlists whole, gofi
// sorts them itself, and ties fall to the playlists' names and then their refs. Where a server
// sorts them, ties fall to the server's own tiebreak. The zero value names no order.
type PlaylistSort int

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

// DecadeYears is how many years the decade [AlbumQuery.Decade] names spans.
const DecadeYears = 10

// TotalUnknown is the [Page.Total] of a listing whose source does not report its size.
const TotalUnknown = -1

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
	// gofi sorts albums itself, an album without a year counts as year 0 and comes first. A server
	// places such albums by its own rules.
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

// The failures of a query a listing refuses.
var (
	// ErrBadListQuery is returned by a listing for a negative offset or a limit below 1. A
	// source's artists are one such listing.
	ErrBadListQuery = errors.New("invalid list query")
	// ErrBadAlbumQuery is returned by an album listing for a negative offset or a limit below 1.
	ErrBadAlbumQuery = errors.New("invalid album query")
)

// ErrUnsupportedSort is returned by an album or a playlist listing for an order its source cannot
// list in, before any request.
//
// It matches [errors.ErrUnsupported].
var ErrUnsupportedSort = fmt.Errorf("%w: sort", errors.ErrUnsupported)

// String names the order, such as added or year.
//
// Returns:
//   - string: the name, or AlbumSort(n) for a value that names no order.
func (s AlbumSort) String() string {
	switch s {
	case SortAdded:
		return "added"
	case SortName:
		return "name"
	case SortArtist:
		return "artist"
	case SortYear:
		return "year"
	case SortPlays:
		return "plays"
	case SortRandom:
		return "random"
	default:
		return "AlbumSort(" + strconv.Itoa(int(s)) + ")"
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

// TrackSorts returns every track order, in menu order: artist, title, album, recently added and
// length.
//
// Returns:
//   - []TrackSort: the orders, in a new slice.
func TrackSorts() []TrackSort {
	return []TrackSort{TrackArtist, TrackTitle, TrackAlbum, TrackAdded, TrackLength}
}

// CheckTrackQuery refuses a track page that starts before the first track or holds none, and an
// order outside [TrackSorts]. Neither then costs a request.
//
// Parameters:
//   - query: the page.
//
// Returns:
//   - error: [ErrBadListQuery], [ErrUnsupportedSort], or nil.
func CheckTrackQuery(query TrackQuery) error {
	err := CheckListQuery(ListQuery{Offset: query.Offset, Limit: query.Limit})
	if err != nil {
		return err
	}

	if !slices.Contains(TrackSorts(), query.Sort) {
		return fmt.Errorf("%w: %s", ErrUnsupportedSort, query.Sort)
	}

	return nil
}

// DecadeOf returns the first year of the decade a year falls in, as [AlbumQuery.Decade] names it,
// such as 1990 for 1998.
//
// Parameters:
//   - year: the year.
//
// Returns:
//   - int: the decade's first year.
func DecadeOf(year int) int {
	return year / DecadeYears * DecadeYears
}

// CheckAlbumQuery refuses an album page that starts before the first album or holds none. It
// refuses an order outside [AlbumSorts] too, and a random order run the other way. None of these
// then costs a request.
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

	if !slices.Contains(AlbumSorts(), query.Sort) || query.Reversed && query.Sort == SortRandom {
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

// CheckPlaylistQuery refuses a playlist page that starts before the first playlist or holds none.
//
// It refuses an order the source does not offer too. Neither then costs a request.
//
// Parameters:
//   - query: the page.
//   - offered: the orders the source offers, as [OfferedPlaylistSorts] reads them.
//
// Returns:
//   - error: [ErrBadListQuery], [ErrUnsupportedSort], or nil.
func CheckPlaylistQuery(query PlaylistQuery, offered []PlaylistSort) error {
	err := CheckListQuery(ListQuery{Offset: query.Offset, Limit: query.Limit})
	if err != nil {
		return err
	}

	if !slices.Contains(OfferedPlaylistSorts(offered), query.Sort) {
		return fmt.Errorf("%w: %s", ErrUnsupportedSort, query.Sort)
	}

	return nil
}
