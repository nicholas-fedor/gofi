// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// The directions of a SortOrder field.
const (
	// orderAscending lists the lowest value first.
	orderAscending = "Ascending"
	// orderDescending lists the highest value first.
	orderDescending = "Descending"
	// byDateCreated sorts by when the server added each item, with ties by name.
	byDateCreated = "DateCreated,SortName"
	// newestThenName runs the first field newest first and the name A to Z.
	newestThenName = "Descending,Ascending"
)

// albumOrder returns the SortBy and SortOrder parameters that list albums in an order.
//
// Each order but the random one ends with SortName, which breaks ties between albums that share a
// date, an artist, a year, or a play count, so adjacent pages never repeat or skip an album. Some
// server versions add no tiebreak of their own. PlayCount is the user's play count of the album
// item itself.
//
// Reversed runs the order's first field the other way and keeps its tiebreak by name.
//
// Parameters:
//   - page: the listing, whose order and direction are read.
//
// Returns:
//   - sortBy: the SortBy parameter.
//   - sortOrder: the SortOrder parameter, one direction for each SortBy field.
//   - err: [catalog.ErrUnsupportedSort] for a value that is not an order, or the random order run
//     the other way.
//
//nolint:nonamedreturns // Same-type returns need names.
func albumOrder(page *catalog.AlbumQuery) (sortBy, sortOrder string, err error) {
	sortBy, sortOrder, err = albumSortFields(page.Sort)
	if err != nil || !page.Reversed {
		return sortBy, sortOrder, err
	}

	if page.Sort == catalog.SortRandom {
		return "", "", fmt.Errorf("albums: %w: %s reversed", catalog.ErrUnsupportedSort, page.Sort)
	}

	return sortBy, flipFirst(sortOrder), nil
}

// artistOrder returns the SortBy and SortOrder parameters that list album artists in an order. The
// orders are by name, and by when the server added each with the newest first and ties by name.
// Reversed runs the first field the other way.
//
// Parameters:
//   - page: the listing, whose order and direction are read.
//
// Returns:
//   - sortBy: the SortBy parameter.
//   - sortOrder: the SortOrder parameter, one direction for each SortBy field.
//   - err: [catalog.ErrUnsupportedSort] for an order the server cannot list artists in, such as by
//     their album counts.
//
//nolint:nonamedreturns // Same-type returns need names.
func artistOrder(page *catalog.ArtistQuery) (sortBy, sortOrder string, err error) {
	switch page.Sort {
	case catalog.ArtistName:
		sortBy, sortOrder = "SortName", orderAscending
	case catalog.ArtistAdded:
		sortBy, sortOrder = byDateCreated, newestThenName
	default:
		return "", "", fmt.Errorf("artists: %w: %s", catalog.ErrUnsupportedSort, page.Sort)
	}

	if page.Reversed {
		sortOrder = flipFirst(sortOrder)
	}

	return sortBy, sortOrder, nil
}

// trackOrder returns the SortBy and SortOrder parameters that list tracks in an order.
//
// Each order ends with SortName, which breaks ties between tracks that share an album, a date, or a
// length, so adjacent pages never repeat or skip a track. Reversed runs the order's first field the
// other way and keeps the rest.
//
// Parameters:
//   - page: the listing, whose order and direction are read.
//
// Returns:
//   - sortBy: the SortBy parameter.
//   - sortOrder: the SortOrder parameter, one direction for each SortBy field.
//   - err: [catalog.ErrUnsupportedSort] for a value that is not an order.
//
//nolint:nonamedreturns // Same-type returns need names.
func trackOrder(page *catalog.TrackQuery) (sortBy, sortOrder string, err error) {
	switch page.Sort {
	case catalog.TrackArtist:
		sortBy, sortOrder = "AlbumArtist,Album,ParentIndexNumber,IndexNumber,SortName",
			"Ascending,Ascending,Ascending,Ascending,Ascending"
	case catalog.TrackTitle:
		sortBy, sortOrder = "SortName", orderAscending
	case catalog.TrackAlbum:
		sortBy, sortOrder = "Album,ParentIndexNumber,IndexNumber,SortName", "Ascending,Ascending,Ascending,Ascending"
	case catalog.TrackAdded:
		sortBy, sortOrder = byDateCreated, newestThenName
	case catalog.TrackLength:
		sortBy, sortOrder = "Runtime,SortName", "Ascending,Ascending"
	default:
		return "", "", fmt.Errorf("tracks: %w: %s", catalog.ErrUnsupportedSort, page.Sort)
	}

	if page.Reversed {
		sortOrder = flipFirst(sortOrder)
	}

	return sortBy, sortOrder, nil
}

// albumSortFields returns the fields an album order sorts by and the direction of each, the way the
// order runs first.
//
// Parameters:
//   - sort: the order.
//
// Returns:
//   - sortBy: the SortBy parameter.
//   - sortOrder: the SortOrder parameter, one direction for each SortBy field.
//   - err: [catalog.ErrUnsupportedSort] for a value that is not an order.
//
//nolint:nonamedreturns // Same-type returns need names.
func albumSortFields(sort catalog.AlbumSort) (sortBy, sortOrder string, err error) {
	switch sort {
	case catalog.SortAdded:
		return byDateCreated, newestThenName, nil
	case catalog.SortName:
		return "SortName", "Ascending", nil
	case catalog.SortArtist:
		return "AlbumArtist,SortName", "Ascending,Ascending", nil
	case catalog.SortYear:
		return "ProductionYear,SortName", "Ascending,Ascending", nil
	case catalog.SortPlays:
		return "PlayCount,SortName", newestThenName, nil
	case catalog.SortRandom:
		return "Random", "Ascending", nil
	default:
		return "", "", fmt.Errorf("albums: %w: %s", catalog.ErrUnsupportedSort, sort)
	}
}

// flipFirst returns a SortOrder parameter with its first direction turned the other way.
//
// Parameters:
//   - sortOrder: the SortOrder parameter, one direction for each SortBy field.
//
// Returns:
//   - string: the parameter with its first direction flipped and the rest as they were.
func flipFirst(sortOrder string) string {
	first, rest, _ := strings.Cut(sortOrder, ",")

	flipped := orderAscending
	if first == orderAscending {
		flipped = orderDescending
	}

	if rest == "" {
		return flipped
	}

	return flipped + "," + rest
}
