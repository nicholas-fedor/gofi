// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import "slices"

// SupportedSort returns the order a source lists albums in when it is asked for chosen: chosen
// itself when the source offers it, and recently added otherwise, which every source supports.
//
// Parameters:
//   - offered: the orders the source offers.
//   - chosen: the chosen order.
//
// Returns:
//   - AlbumSort: the order to list in.
func SupportedSort(offered []AlbumSort, chosen AlbumSort) AlbumSort {
	if slices.Contains(offered, chosen) {
		return chosen
	}

	return SortAdded
}

// OfferedPlaylistSorts returns the playlist orders a source offers: those it declares, its
// default first, or its own order alone for a source that declares none.
//
// Parameters:
//   - declared: the orders the source declares, in menu order.
//
// Returns:
//   - []PlaylistSort: the orders, in a new slice.
func OfferedPlaylistSorts(declared []PlaylistSort) []PlaylistSort {
	if len(declared) == 0 {
		return []PlaylistSort{PlaylistSourceOrder}
	}

	return slices.Clone(declared)
}

// SupportedPlaylistSort returns the order a source lists its playlists in when it is asked for
// chosen: chosen itself when the source offers it, and the source's default otherwise.
//
// Parameters:
//   - declared: the orders the source declares, in menu order.
//   - chosen: the chosen order.
//
// Returns:
//   - PlaylistSort: the order to list in.
func SupportedPlaylistSort(declared []PlaylistSort, chosen PlaylistSort) PlaylistSort {
	offered := OfferedPlaylistSorts(declared)
	if slices.Contains(offered, chosen) {
		return chosen
	}

	return offered[0]
}
