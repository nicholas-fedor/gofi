// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestSupportedSort covers an order the source offers being kept, and any other order, or any
// order of a source that offers none, falling back to recently added.
func TestSupportedSort(t *testing.T) {
	t.Parallel()

	offered := []AlbumSort{SortAdded, SortName, SortYear}

	// tests lists each chosen order with the order listed.
	tests := []struct {
		// name names the case.
		name string
		// offered is the orders the source offers.
		offered []AlbumSort
		// chosen is the order asked for.
		chosen AlbumSort
		// want is the order listed.
		want AlbumSort
	}{
		{name: "offered", offered: offered, chosen: SortYear, want: SortYear},
		{name: "not offered", offered: offered, chosen: SortPlays, want: SortAdded},
		{name: "none offered", offered: nil, chosen: SortName, want: SortAdded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, SupportedSort(tt.offered, tt.chosen))
		})
	}
}

// TestSupportedPlaylistSort covers a playlist order the source offers being kept, any other
// order falling back to the source's default, its first, and a source that offers none listing
// in its own order.
func TestSupportedPlaylistSort(t *testing.T) {
	t.Parallel()

	offered := []PlaylistSort{PlaylistSourceOrder, PlaylistName, PlaylistTracks}

	// tests lists each chosen order with the order listed.
	tests := []struct {
		// name names the case.
		name string
		// offered is the orders the source offers.
		offered []PlaylistSort
		// chosen is the order asked for.
		chosen PlaylistSort
		// want is the order listed.
		want PlaylistSort
	}{
		{name: "offered", offered: offered, chosen: PlaylistTracks, want: PlaylistTracks},
		{name: "not offered", offered: offered, chosen: PlaylistAdded, want: PlaylistSourceOrder},
		{
			name: "default", offered: []PlaylistSort{PlaylistAdded, PlaylistName}, chosen: PlaylistChanged,
			want: PlaylistAdded,
		},
		{name: "none chosen", offered: []PlaylistSort{PlaylistName}, chosen: 0, want: PlaylistName},
		{name: "none offered", offered: nil, chosen: PlaylistName, want: PlaylistSourceOrder},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, SupportedPlaylistSort(tt.offered, tt.chosen))
		})
	}
}

// TestOfferedPlaylistSorts covers the orders a source offers: those it declares, in their order
// and in a new slice, or its own order alone for a source that declares none.
func TestOfferedPlaylistSorts(t *testing.T) {
	t.Parallel()

	declared := []PlaylistSort{PlaylistAdded, PlaylistName}

	assert.Equal(t, declared, OfferedPlaylistSorts(declared))
	assert.Equal(t, []PlaylistSort{PlaylistSourceOrder}, OfferedPlaylistSorts(nil))

	offered := OfferedPlaylistSorts(declared)
	offered[0] = PlaylistTracks

	assert.Equal(t, PlaylistAdded, declared[0])
}
