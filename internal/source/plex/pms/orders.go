// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// The sorts of a music library's listings, as the sort parameter of a media query takes them. A
// field without a direction sorts ascending, and :desc turns it the other way. Fields outside the
// listed item are scoped, as media queries allow.
const (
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
	// byAlbumArtistBackward sorts tracks by album artist from Z to A, each artist's tracks in their
	// order.
	byAlbumArtistBackward = "artist.titleSort:desc,album.titleSort,album.year,track.absoluteIndex,track.index," +
		"track.titleSort,track.id"
	// byTrackTitle sorts tracks by sort title, A to Z, then by ID so that pages never share or skip
	// a track.
	byTrackTitle = "track.titleSort,track.id"
	// byTrackTitleBackward sorts tracks by sort title, Z to A.
	byTrackTitleBackward = "track.titleSort:desc,track.id"
	// byTrackAlbum sorts tracks by album, A to Z, each album's tracks by disc and number.
	byTrackAlbum = "album.titleSort,track.absoluteIndex,track.index,track.id"
	// byTrackAlbumBackward sorts tracks by album, Z to A, each album's tracks by disc and number.
	byTrackAlbumBackward = "album.titleSort:desc,track.absoluteIndex,track.index,track.id"
	// newestTracks sorts tracks by when the server added each, newest first.
	newestTracks = "track.addedAt:desc,track.id"
	// oldestTracks sorts tracks by when the server added each, oldest first.
	oldestTracks = "track.addedAt,track.id"
	// shortestFirst sorts tracks by length, shortest first.
	shortestFirst = "track.duration,track.id"
	// longestFirst sorts tracks by length, longest first.
	longestFirst = "track.duration:desc,track.id"
)

// albumOrder returns the sort parameter that lists a music library's albums in a query's order,
// either way. Run the other way, an order's first field takes the other direction and its
// tiebreaks stay as they are.
//
// Parameters:
//   - query: the listing, whose order and direction are read.
//
// Returns:
//   - string: the sort parameter, such as addedAt:desc.
//   - error: [catalog.ErrUnsupportedSort] for a value that is not an album order, or the random
//     order run the other way.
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

// artistOrder returns the sort parameter that lists a music library's artists in a query's order,
// either way: by sort title, or by when the server added each, newest first.
//
// Parameters:
//   - query: the listing, whose order and direction are read.
//
// Returns:
//   - string: the sort parameter, such as titleSort.
//   - error: [catalog.ErrUnsupportedSort] for an order the server cannot list artists in, such as
//     by their album counts.
func artistOrder(query *catalog.ArtistQuery) (string, error) {
	var forward, backward string

	switch query.Sort {
	case catalog.ArtistName:
		forward, backward = byTitle, byTitleBackward
	case catalog.ArtistAdded:
		forward, backward = newestFirst, oldestAdded
	default:
		return "", fmt.Errorf("list artists: %w: %s", catalog.ErrUnsupportedSort, query.Sort)
	}

	if query.Reversed {
		return backward, nil
	}

	return forward, nil
}

// trackOrder returns the sort parameter that lists a music library's tracks in a query's order,
// either way. Run the other way, an order's first field takes the other direction and its
// tiebreaks stay as they are.
//
// Parameters:
//   - query: the listing, whose order and direction are read.
//
// Returns:
//   - string: the sort parameter, such as track.duration,track.id.
//   - error: [catalog.ErrUnsupportedSort] for a value that is not a track order.
func trackOrder(query *catalog.TrackQuery) (string, error) {
	var forward, backward string

	switch query.Sort {
	case catalog.TrackArtist:
		forward, backward = byAlbumArtist, byAlbumArtistBackward
	case catalog.TrackTitle:
		forward, backward = byTrackTitle, byTrackTitleBackward
	case catalog.TrackAlbum:
		forward, backward = byTrackAlbum, byTrackAlbumBackward
	case catalog.TrackAdded:
		forward, backward = newestTracks, oldestTracks
	case catalog.TrackLength:
		forward, backward = shortestFirst, longestFirst
	default:
		return "", fmt.Errorf("list tracks: %w: %s", catalog.ErrUnsupportedSort, query.Sort)
	}

	if query.Reversed {
		return backward, nil
	}

	return forward, nil
}
