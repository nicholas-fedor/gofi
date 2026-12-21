// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestSorts covers the orders gofi lists its own playlists in, in menu order with the default
// first, each call returning its own slice.
func TestSorts(t *testing.T) {
	t.Parallel()

	sorts := Sorts()
	assert.Equal(t, []catalog.PlaylistSort{
		catalog.PlaylistAdded, catalog.PlaylistName, catalog.PlaylistChanged, catalog.PlaylistTracks,
	}, sorts)
	assert.Equal(t, DefaultSort, sorts[0])

	sorts[0] = catalog.PlaylistTracks
	assert.Equal(t, DefaultSort, Sorts()[0])
}

// TestParseSort covers reading each order by its name in any case, and the refusal of a name that
// belongs to none of the orders gofi offers. The refusal lists the names of those orders.
func TestParseSort(t *testing.T) {
	t.Parallel()

	for _, order := range Sorts() {
		parsed, err := ParseSort(" " + order.String() + " ")
		require.NoError(t, err)
		assert.Equal(t, order, parsed)
	}

	parsed, err := ParseSort("Tracks")
	require.NoError(t, err)
	assert.Equal(t, catalog.PlaylistTracks, parsed)

	for _, name := range []string{"source", "", "plays"} {
		_, err = ParseSort(name)
		require.ErrorIs(t, err, ErrBadSort, name)
		assert.ErrorContains(t, err, "playlists sort by "+SortNames(), name)
	}
}

// TestSortNames covers the names of the orders gofi lists its own playlists in, in menu order, as
// the CLI's help and refusal write them.
func TestSortNames(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "added, name, changed, or tracks", SortNames())
}
