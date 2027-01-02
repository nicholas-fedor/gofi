// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestSortingEqual covers two sets of orders being the same only when every kind names the same
// orders in the same menu order.
func TestSortingEqual(t *testing.T) {
	t.Parallel()

	orders := func() Sorting {
		return Sorting{
			Albums: catalog.AlbumSorts(), Reversible: []catalog.AlbumSort{catalog.SortYear},
			Artists: catalog.ArtistSorts(), Tracks: catalog.TrackSorts(),
		}
	}

	same, other := orders(), orders()
	assert.True(t, same.Equal(&other))

	// changes lists a change to each kind of order.
	changes := []func(s *Sorting){
		func(s *Sorting) { s.Albums = s.Albums[1:] },
		func(s *Sorting) { s.Reversible = nil },
		func(s *Sorting) { slices.Reverse(s.Artists) },
		func(s *Sorting) { s.Tracks = append(s.Tracks, catalog.TrackTitle) },
	}

	for _, change := range changes {
		changed := orders()
		change(&changed)

		assert.False(t, same.Equal(&changed))
	}
}
