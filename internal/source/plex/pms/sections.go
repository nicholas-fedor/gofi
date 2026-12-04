// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"fmt"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Item types and sorts of a music library's listings. Each listing is one request for one page,
// and the server reports the listing's total with it.
const (
	// artistType is the item type of artists in a library query.
	artistType = "8"
	// albumType is the item type of albums in a library query.
	albumType = "9"
	// trackType is the item type of tracks in a library query.
	trackType = "10"
	// byTitle sorts a listing by each item's sort title, the order of the server's Title sort.
	byTitle = "titleSort"
	// newestFirst sorts a listing by when the server added each item, newest first.
	newestFirst = "addedAt:desc"
	// byArtistAlbums sorts albums by album artist and then by title. It is the key servers
	// advertise for their Album Artist sort of albums, which ends with fields that break every
	// tie.
	byArtistAlbums = "artist.titleSort,album.titleSort,album.index,album.id,album.originallyAvailableAt"
	// oldestFirst sorts albums by year, oldest first, and then by title. A field without a
	// direction sorts ascending.
	oldestFirst = "year,titleSort"
	// mostPlayed sorts albums by how many times they were played, most first.
	mostPlayed = "viewCount:desc"
	// shuffled lists items in a random order, shuffled again on every request. Servers do not
	// advertise it among their album sorts, but other Plex clients rely on it.
	shuffled = "random"
	// byAlbumArtist sorts tracks by album artist, album, album year, disc, track number and title,
	// then by ID so that pages never share or skip a track. It is the key servers advertise for
	// their default Album Artist sort of tracks, so it needs no fallback to the titleSort sort.
	// Fields outside the track are scoped, as media queries allow. A track's absoluteIndex is its
	// disc.
	byAlbumArtist = "artist.titleSort,album.titleSort,album.year,track.absoluteIndex,track.index,track.titleSort," +
		"track.id"
)

// Albums returns one page of a music library's albums, in an order. A random order is
// shuffled again on every request.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//   - sort: the order of the listing.
//   - start: how many albums to skip.
//   - size: the most albums to return, at least 1.
//
// Returns:
//   - []Metadata: the albums, none past the end.
//   - int: the number of albums in the library.
//   - error: an error for a key that is not all digits or a page that starts before the first
//     item or holds none, or [catalog.ErrUnsupportedSort] for a value that names no order, all
//     before any request, or the call failure.
func (s *MediaServer) Albums(
	ctx context.Context, sectionKey string, sort catalog.AlbumSort, start, size int,
) ([]Metadata, int, error) {
	order, err := albumOrder(sort)
	if err != nil {
		return nil, 0, err
	}

	return s.sectionPage(ctx, sectionKey, albumType, order, start, size)
}

// AllTracks returns one page of a music library's tracks with their files, sorted by album
// artist, album, disc and track number. Each request sorts the whole library, so the server
// may take a while over the first page of a large one.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//   - start: how many tracks to skip.
//   - size: the most tracks to return, at least 1.
//
// Returns:
//   - []Metadata: the tracks, none past the end.
//   - int: the number of tracks in the library.
//   - error: an error before any request for a key that is not all digits or a page that starts
//     before the first item or holds none, or the call failure.
func (s *MediaServer) AllTracks(ctx context.Context, sectionKey string, start, size int) ([]Metadata, int, error) {
	return s.sectionPage(ctx, sectionKey, trackType, byAlbumArtist, start, size)
}

// Artists returns one page of a music library's artists, sorted by name.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//   - start: how many artists to skip.
//   - size: the most artists to return, at least 1.
//
// Returns:
//   - []Metadata: the artists, none past the end.
//   - int: the number of artists in the library.
//   - error: an error before any request for a key that is not all digits or a page that starts
//     before the first item or holds none, or the call failure.
func (s *MediaServer) Artists(ctx context.Context, sectionKey string, start, size int) ([]Metadata, int, error) {
	return s.sectionPage(ctx, sectionKey, artistType, byTitle, start, size)
}

// albumOrder returns the sort parameter that lists a music library's albums in an order.
//
// Parameters:
//   - sort: the order.
//
// Returns:
//   - string: the sort parameter, such as addedAt:desc.
//   - error: [catalog.ErrUnsupportedSort] for a value that names no order.
func albumOrder(sort catalog.AlbumSort) (string, error) {
	switch sort {
	case catalog.SortAdded:
		return newestFirst, nil
	case catalog.SortName:
		return byTitle, nil
	case catalog.SortArtist:
		return byArtistAlbums, nil
	case catalog.SortYear:
		return oldestFirst, nil
	case catalog.SortPlays:
		return mostPlayed, nil
	case catalog.SortRandom:
		return shuffled, nil
	default:
		return "", fmt.Errorf("list albums: %w: %s", catalog.ErrUnsupportedSort, sort)
	}
}

// sectionPage returns one page of a music library's items of one type in one order, through a
// single request. A page of none is refused. Some servers read it as no limit, which is slow on
// a large library.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//   - itemType: the item type in a library query, such as 9 for albums.
//   - sort: the order of the listing, such as addedAt:desc.
//   - start: how many items to skip.
//   - size: the most items to return, at least 1.
//
// Returns:
//   - []Metadata: the items, none past the end.
//   - int: the number of items of the type in the library.
//   - error: an error before any request for a key that is not all digits or a page that starts
//     before the first item or holds none, or the call failure.
func (s *MediaServer) sectionPage(
	ctx context.Context, sectionKey, itemType, sort string, start, size int,
) ([]Metadata, int, error) {
	err := checkKey(sectionKey)
	if err != nil {
		return nil, 0, err
	}

	target := s.base.JoinPath("library", "sections", sectionKey, "all")

	return s.pageAt(ctx, target, url.Values{"type": {itemType}, "sort": {sort}}, start, size)
}
