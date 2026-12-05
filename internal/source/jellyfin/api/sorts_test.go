// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestAlbumOrderReversed covers each album order run the other way: its first field flips and its
// tiebreak by name stays A to Z. A random order run the other way is refused.
func TestAlbumOrderReversed(t *testing.T) {
	t.Parallel()

	// tests lists each order with the SortOrder it sends the other way.
	tests := []struct {
		sortOrder string
		sort      catalog.AlbumSort
	}{
		{sort: catalog.SortAdded, sortOrder: "Ascending,Ascending"},
		{sort: catalog.SortName, sortOrder: "Descending"},
		{sort: catalog.SortArtist, sortOrder: "Descending,Ascending"},
		{sort: catalog.SortYear, sortOrder: "Descending,Ascending"},
		{sort: catalog.SortPlays, sortOrder: "Ascending,Ascending"},
	}

	for _, tt := range tests {
		_, sortOrder, err := albumOrder(&catalog.AlbumQuery{
			Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: tt.sort, Reversed: true,
		})
		require.NoError(t, err, tt.sort.String())
		assert.Equal(t, tt.sortOrder, sortOrder, tt.sort.String())
	}

	_, _, err := albumOrder(&catalog.AlbumQuery{
		Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: catalog.SortRandom, Reversed: true,
	})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
}
