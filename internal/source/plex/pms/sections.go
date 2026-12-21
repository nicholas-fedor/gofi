// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"net/url"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Item types of a music library's listings. Each listing is one request for one page, and the
// server reports the listing's total with it.
const (
	// typeParam names the item type in a library query.
	typeParam = "type"
	// artistType is the item type of artists in a library query.
	artistType = "8"
	// albumType is the item type of albums in a library query.
	albumType = "9"
	// trackType is the item type of tracks in a library query.
	trackType = "10"
)

// Albums returns one page of a music library's albums, in an order.
//
// A random order is shuffled again on every request. A genre or a decade keeps the page to its
// albums, in the same order. The library keys each genre with a tag ID of its own, which one more
// request looks up by the genre's name.
//
// Parameters:
//   - ctx: bounds the calls.
//   - sectionKey: the library's key.
//   - query: the listing's order, and its genre or decade where set. Its artist, offset, and limit
//     are not read.
//   - start: how many albums to skip.
//   - size: the most albums to return, at least 1.
//
// Returns:
//   - []Metadata: the albums, or none past the end or for a genre none of the library's albums has.
//   - int: the number of albums the listing holds.
//   - error: an error for a key that is not all digits or a page that starts before the first item
//     or has a size below 1, or [catalog.ErrUnsupportedSort] for a value that is not an album
//     order, all before any request, or the call failure.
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

// AllTracks returns one page of a music library's tracks with their files, in a query's order,
// either way. Each request sorts the whole library, so the server may be slow to return the first
// page of a large one.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//   - query: the listing's order and direction, without its offset and limit being read.
//   - start: how many tracks to skip.
//   - size: the most tracks to return, at least 1.
//
// Returns:
//   - []Metadata: the tracks, or none past the end.
//   - int: the number of tracks in the library.
//   - error: an error before any request for a key that is not all digits or a page that starts
//     before the first item or has a size below 1, [catalog.ErrUnsupportedSort] for a value that
//     is not a track order, or the call failure.
func (s *MediaServer) AllTracks(
	ctx context.Context, sectionKey string, query *catalog.TrackQuery, start, size int,
) ([]Metadata, int, error) {
	order, err := trackOrder(query)
	if err != nil {
		return nil, 0, err
	}

	return s.sectionPage(ctx, sectionKey, url.Values{typeParam: {trackType}, "sort": {order}}, start, size)
}

// Artists returns one page of a music library's artists by name or by when the server added each,
// either way.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//   - query: the listing's order and direction, without its offset and limit being read.
//   - start: how many artists to skip.
//   - size: the most artists to return, at least 1.
//
// Returns:
//   - []Metadata: the artists, or none past the end.
//   - int: the number of artists in the library.
//   - error: an error before any request for a key that is not all digits or a page that starts
//     before the first item or has a size below 1, [catalog.ErrUnsupportedSort] for an order the
//     server cannot list artists in, or the call failure.
func (s *MediaServer) Artists(
	ctx context.Context, sectionKey string, query *catalog.ArtistQuery, start, size int,
) ([]Metadata, int, error) {
	order, err := artistOrder(query)
	if err != nil {
		return nil, 0, err
	}

	return s.sectionPage(ctx, sectionKey, url.Values{typeParam: {artistType}, "sort": {order}}, start, size)
}

// sectionPage returns one page of a music library's items, through one request, or refuses a page
// of none.
//
// Parameters:
//   - ctx: bounds the call.
//   - sectionKey: the library's key.
//   - params: the media query, with the item type, such as 9 for albums, and the order.
//   - start: how many items to skip.
//   - size: the most items to return, at least 1.
//
// Returns:
//   - []Metadata: the items, or none past the end.
//   - int: the number of items the query selects in the library.
//   - error: an error before any request for a key that is not all digits or a page that starts
//     before the first item or has a size below 1, or the call failure.
func (s *MediaServer) sectionPage(
	ctx context.Context, sectionKey string, params url.Values, start, size int,
) ([]Metadata, int, error) {
	err := checkKey(sectionKey)
	if err != nil {
		return nil, 0, err
	}

	target := s.base.JoinPath("library", "sections", url.PathEscape(sectionKey), "all")

	return s.pageAt(ctx, target, params, start, size)
}
