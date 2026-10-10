// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAlbumSortString covers the name of every album order, and of a value that names none.
func TestAlbumSortString(t *testing.T) {
	t.Parallel()

	// tests lists each order and its name.
	tests := []struct {
		// want is the name.
		want string
		// sort is the order.
		sort AlbumSort
	}{
		{want: "added", sort: SortAdded},
		{want: "name", sort: SortName},
		{want: "artist", sort: SortArtist},
		{want: "year", sort: SortYear},
		{want: "plays", sort: SortPlays},
		{want: "random", sort: SortRandom},
		{want: "AlbumSort(99)", sort: AlbumSort(99)},
		{want: "AlbumSort(-1)", sort: AlbumSort(-1)},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.sort.String())
		})
	}
}

// TestAlbumSortZero covers the zero order being the most recently added first, which a query
// that names no order gets.
func TestAlbumSortZero(t *testing.T) {
	t.Parallel()

	var query AlbumQuery

	assert.Equal(t, SortAdded, query.Sort)
}

// TestErrUnsupportedSort covers the refusal of an order matching errors.ErrUnsupported, which
// callers check to tell a missing feature from a failure.
func TestErrUnsupportedSort(t *testing.T) {
	t.Parallel()

	assert.ErrorIs(t, ErrUnsupportedSort, errors.ErrUnsupported)
}
