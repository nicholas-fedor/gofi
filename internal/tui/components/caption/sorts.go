// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import "github.com/nicholas-fedor/gofi/internal/catalog"

// SortName returns the name the sort picker and the sort menu give an album order, as the
// Albums and Playlists panels show it.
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
