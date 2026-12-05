// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import "github.com/nicholas-fedor/gofi/internal/catalog"

// The names of the playlist orders that no album order shares.
const (
	// sourceOrder names a source's own order of its playlists, which no source documents.
	sourceOrder = "Source order"
	// recentlyChanged names the most recently changed playlists first.
	recentlyChanged = "Recently changed"
)

// SortName returns the name the Albums panel's sort picker and sort menu give an album order.
//
// The playlist orders an album order shares take its name too.
//
// Parameters:
//   - order: the order.
//
// Returns:
//   - string: the name, such as Recently added or Most played.
func SortName(order catalog.AlbumSort) string {
	switch order {
	case catalog.SortAdded:
		return "Recently added"
	case catalog.SortName:
		return "Name"
	case catalog.SortArtist:
		return "Artist"
	case catalog.SortYear:
		return "Year"
	case catalog.SortPlays:
		return "Most played"
	case catalog.SortRandom:
		return "Random"
	default:
		return order.String()
	}
}

// PlaylistSortName returns the name the Playlists panel's sort picker and sort menu give a
// playlist order.
//
// The orders an album order shares take its name, such as Recently added.
//
// Parameters:
//   - order: the order.
//   - count: the title of the listing's count column, such as Tracks or Videos, which names the
//     order by count.
//
// Returns:
//   - string: the name, such as Source order or Recently changed.
func PlaylistSortName(order catalog.PlaylistSort, count string) string {
	switch order {
	case catalog.PlaylistSourceOrder:
		return sourceOrder
	case catalog.PlaylistAdded:
		return SortName(catalog.SortAdded)
	case catalog.PlaylistName:
		return SortName(catalog.SortName)
	case catalog.PlaylistChanged:
		return recentlyChanged
	case catalog.PlaylistTracks:
		return count
	default:
		return order.String()
	}
}

// TrackSortName returns the name the Tracks panel's sort picker and sort menu give a track order.
//
// Parameters:
//   - order: the order.
//
// Returns:
//   - string: the name, such as Artist or Recently added.
func TrackSortName(order catalog.TrackSort) string {
	switch order {
	case catalog.TrackArtist:
		return SortName(catalog.SortArtist)
	case catalog.TrackTitle:
		return "Title"
	case catalog.TrackAlbum:
		return "Album"
	case catalog.TrackAdded:
		return SortName(catalog.SortAdded)
	case catalog.TrackLength:
		return "Length"
	default:
		return order.String()
	}
}

// ArtistSortName returns the name the Artists panel's sort picker and sort menu give an artist
// order.
//
// Parameters:
//   - order: the order.
//
// Returns:
//   - string: the name, such as Name or Recently added.
func ArtistSortName(order catalog.ArtistSort) string {
	switch order {
	case catalog.ArtistName:
		return SortName(catalog.SortName)
	case catalog.ArtistAlbums:
		return "Albums"
	case catalog.ArtistAdded:
		return SortName(catalog.SortAdded)
	default:
		return order.String()
	}
}
