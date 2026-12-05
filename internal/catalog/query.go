// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"errors"
	"fmt"
	"slices"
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

// ArtistQuery selects one page of a source's artists.
type ArtistQuery struct {
	// Offset is how many artists of the listing come before the page.
	Offset int
	// Limit is the most artists the page holds.
	Limit int
	// Sort is the order of the listing. The zero value, [ArtistName], lists the artists by name.
	Sort ArtistSort
	// Reversed runs the order the other way: names from Z to A, the fewest albums first, or the
	// oldest added first. Artists missing what the order sorts by still come last.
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
// It is a query of its own, apart from [ListQuery], because the favorite and play listings that
// take a ListQuery have no order to choose.
type PlaylistQuery struct {
	// Offset is how many playlists of the listing come before the page.
	Offset int
	// Limit is the most playlists the page holds.
	Limit int
	// Sort is the order of the listing, one of those the source offers.
	Sort PlaylistSort
	// Reversed runs the order the other way: the oldest added first, names from Z to A, the least
	// recently changed first, or the fewest tracks first. Playlists missing what the order sorts
	// by still come last. The source's own order never runs the other way.
	Reversed bool
}

// DecadeYears is how many years the decade [AlbumQuery.Decade] names spans.
const DecadeYears = 10

// TotalUnknown is the [Page.Total] of a listing whose source does not report its size.
const TotalUnknown = -1

// The failures of a query a listing refuses.
var (
	// ErrBadListQuery is returned by a listing for a negative offset or a limit below 1. A
	// source's artists are one such listing.
	ErrBadListQuery = errors.New("invalid list query")
	// ErrBadAlbumQuery is returned by an album listing for a negative offset or a limit below 1.
	ErrBadAlbumQuery = errors.New("invalid album query")
)

// ErrUnsupportedSort is returned by a listing for an order its source cannot list in, before any
// request.
//
// It matches [errors.ErrUnsupported].
var ErrUnsupportedSort = fmt.Errorf("%w: sort", errors.ErrUnsupported)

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

// CheckArtistQuery refuses an artist page that starts before the first artist or holds none, and
// an order outside [ArtistSorts]. Neither then costs a request.
//
// Parameters:
//   - query: the page.
//
// Returns:
//   - error: [ErrBadListQuery], [ErrUnsupportedSort], or nil.
func CheckArtistQuery(query ArtistQuery) error {
	err := CheckListQuery(ListQuery{Offset: query.Offset, Limit: query.Limit})
	if err != nil {
		return err
	}

	if !slices.Contains(ArtistSorts(), query.Sort) {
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
// refuses a value that names no album order too, and a random order run the other way. None of
// these then costs a request. Each source refuses the orders it does not list in itself.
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

	if !query.Sort.named() || query.Reversed && query.Sort == SortRandom {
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
// It refuses an order the source does not offer too, and the source's own order run the other way.
// None of them then costs a request.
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

	if query.Reversed && query.Sort == PlaylistSourceOrder {
		return fmt.Errorf("%w: %s reversed", ErrUnsupportedSort, query.Sort)
	}

	return nil
}
