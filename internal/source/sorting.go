// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Sorting is the orders a listed source lists in.
type Sorting struct {
	// Albums are the album orders, in the sort menu's order.
	Albums []catalog.AlbumSort
	// Reversible are the album orders the source also lists the other way.
	Reversible []catalog.AlbumSort
	// Artists are the artist orders, each either way, in menu order.
	Artists []catalog.ArtistSort
	// Tracks are the track orders, each either way, in menu order.
	Tracks []catalog.TrackSort
}

// Equal reports whether two sets of orders list the same orders in the same menu order.
//
// Parameters:
//   - other: the other orders.
//
// Returns:
//   - bool: whether they do.
func (s *Sorting) Equal(other *Sorting) bool {
	return slices.Equal(s.Albums, other.Albums) && slices.Equal(s.Reversible, other.Reversible) &&
		slices.Equal(s.Artists, other.Artists) && slices.Equal(s.Tracks, other.Tracks)
}
