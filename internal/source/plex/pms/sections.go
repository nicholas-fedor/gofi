// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Item types and sorts of a music library's listings. Each listing is one request for one page,
// and the server reports the listing's total with it.
const (
	// typeParam names the item type in a library query.
	typeParam = "type"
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
	// oldestAdded sorts a listing by when the server added each item, oldest first.
	oldestAdded = "addedAt"
	// byTitleBackward sorts a listing by each item's sort title, Z to A.
	byTitleBackward = "titleSort:desc"
	// byArtistBackward sorts albums by album artist from Z to A, each artist's albums by title.
	byArtistBackward = "artist.titleSort:desc,album.titleSort,album.index,album.id,album.originallyAvailableAt"
	// newestYearFirst sorts albums by year, newest first, and then by title.
	newestYearFirst = "year:desc,titleSort"
	// leastPlayed sorts albums by how many times they were played, least first.
	leastPlayed = "viewCount"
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
// shuffled again on every request. A genre or a decade keeps the page to its albums, in the same
// order. The library keys each genre with a tag ID of its own, so a genre costs one more request,
// which looks the ID up by the genre's name.
//
// Parameters:
//   - ctx: bounds the calls.
//   - sectionKey: the library's key.
//   - query: the listing's order, and its genre or decade where set. Its artist, offset and limit
//     are not read.
//   - start: how many albums to skip.
//   - size: the most albums to return, at least 1.
//
// Returns:
//   - []Metadata: the albums, none past the end or for a genre none of the library's albums
//     carries.
//   - int: the number of albums the listing holds.
//   - error: an error for a key that is not all digits or a page that starts before the first
//     item or holds none, or [catalog.ErrUnsupportedSort] for a value that names no order, all
//     before any request, or the call failure.
func (s *MediaServer) Albums(
	ctx context.Context, sectionKey string, query *catalog.AlbumQuery, start, size int,
) ([]Metadata, int, error) {
	order, err := albumOrder(query)
	if err != nil {
		return nil, 0, err
	}

	params := url.Values{typeParam: {albumType}, "sort": {order}}

	if query.Decade != 0 {
		params.Set(decadeFilter, strconv.Itoa(query.Decade))
	}

	if query.Genre != "" {
		// The page is checked before the genre's lookup, so that a bad page costs no request.
		err = checkPage(start, size)
		if err != nil {
			return nil, 0, err
		}

		tagID, lookupErr := s.genreValue(ctx, sectionKey, query.Genre)
		if lookupErr != nil {
			return nil, 0, lookupErr
		}

		if tagID == "" {
			return nil, 0, nil
		}

		params.Set(genreFilter, tagID)
	}

	return s.sectionPage(ctx, sectionKey, params, start, size)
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
	return s.sectionPage(ctx, sectionKey, url.Values{typeParam: {trackType}, "sort": {byAlbumArtist}}, start, size)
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
	return s.sectionPage(ctx, sectionKey, url.Values{typeParam: {artistType}, "sort": {byTitle}}, start, size)
}

// albumOrder returns the sort parameter that lists a music library's albums in a query's order,
// either way. Run the other way, an order's first field takes the other direction and its
// tiebreaks stay as they are.
//
// Parameters:
//   - query: the listing, whose order and direction are read.
//
// Returns:
//   - string: the sort parameter, such as addedAt:desc.
//   - error: [catalog.ErrUnsupportedSort] for a value that names no order, or the random order run
//     the other way.
func albumOrder(query *catalog.AlbumQuery) (string, error) {
	var forward, backward string

	switch query.Sort {
	case catalog.SortAdded:
		forward, backward = newestFirst, oldestAdded
	case catalog.SortName:
		forward, backward = byTitle, byTitleBackward
	case catalog.SortArtist:
		forward, backward = byArtistAlbums, byArtistBackward
	case catalog.SortYear:
		forward, backward = oldestFirst, newestYearFirst
	case catalog.SortPlays:
		forward, backward = mostPlayed, leastPlayed
	case catalog.SortRandom:
		if query.Reversed {
			return "", fmt.Errorf("list albums: %w: %s reversed", catalog.ErrUnsupportedSort, query.Sort)
		}

		return shuffled, nil
	default:
		return "", fmt.Errorf("list albums: %w: %s", catalog.ErrUnsupportedSort, query.Sort)
	}

	if query.Reversed {
		return backward, nil
	}

	return forward, nil
}

// sectionPage returns one page of a music library's items, through a single request. A page of
// none is refused.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//   - params: the media query, with the item type, such as 9 for albums, and the order.
//   - start: how many items to skip.
//   - size: the most items to return, at least 1.
//
// Returns:
//   - []Metadata: the items, none past the end.
//   - int: the number of items the query selects in the library.
//   - error: an error before any request for a key that is not all digits or a page that starts
//     before the first item or holds none, or the call failure.
func (s *MediaServer) sectionPage(
	ctx context.Context, sectionKey string, params url.Values, start, size int,
) ([]Metadata, int, error) {
	err := checkKey(sectionKey)
	if err != nil {
		return nil, 0, err
	}

	target := s.base.JoinPath("library", "sections", sectionKey, "all")

	return s.pageAt(ctx, target, params, start, size)
}
