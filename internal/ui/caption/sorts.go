// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import "github.com/nicholas-fedor/gofi/internal/media"

// SortName returns the name the sort picker and the sort menu give an album order, as the
// Albums and Playlists panels show it.
//
// Parameters:
//   - order: the order.
//
// Returns:
//   - string: the name, such as Recently added or Most played.
func SortName(order media.AlbumSort) string {
	switch order {
	case media.SortAdded:
		return "Recently added"
	case media.SortName:
		return "Name"
	case media.SortArtist:
		return "Artist"
	case media.SortYear:
		return "Year"
	case media.SortPlays:
		return "Most played"
	case media.SortRandom:
		return "Random"
	default:
		return order.String()
	}
}
