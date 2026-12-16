// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestSortName covers the name of each order, as the sort menu boards list them, and an order
// the boards leave out, which shows by its own name.
func TestSortName(t *testing.T) {
	t.Parallel()

	orders := append(catalog.AlbumSorts(), catalog.SortGenre, catalog.SortTracks, catalog.SortLength)

	names := make([]string, 0, len(orders))
	for _, order := range orders {
		names = append(names, SortName(order))
	}

	assert.Equal(t, []string{
		"Recently added", "Name", "Artist", "Year", "Most played", "Random", "Genre", "Tracks", "Length",
	}, names)
	assert.Equal(t, "AlbumSort(99)", SortName(catalog.AlbumSort(99)))
}

// TestPlaylistSortName covers the name of each playlist order as the boards show it in the sort
// menu of the Playlists view. The count's entry takes the count column's title, and an order the boards leave out
// shows by its own name.
func TestPlaylistSortName(t *testing.T) {
	t.Parallel()

	// tests lists each order with its name.
	tests := []struct {
		// want is the name.
		want string
		// order is the order.
		order catalog.PlaylistSort
	}{
		{want: "Source order", order: catalog.PlaylistSourceOrder},
		{want: "Recently added", order: catalog.PlaylistAdded},
		{want: "Name", order: catalog.PlaylistName},
		{want: "Recently changed", order: catalog.PlaylistChanged},
		{want: "Videos", order: catalog.PlaylistTracks},
		{want: "PlaylistSort(99)", order: catalog.PlaylistSort(99)},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, PlaylistSortName(tt.order, "Videos"))
		})
	}
}

// TestTrackSortName covers the name of each track order as the Tracks sort menu lists them, and an
// order the menu leaves out, which shows by its own name.
func TestTrackSortName(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(catalog.TrackSorts()))
	for _, order := range catalog.TrackSorts() {
		names = append(names, TrackSortName(order))
	}

	assert.Equal(t, []string{"Artist", "Title", "Album", "Recently added", "Length"}, names)
	assert.Equal(t, "TrackSort(99)", TrackSortName(catalog.TrackSort(99)))
}

// TestArtistSortName covers the name of each artist order as the Artists sort menu lists them, and
// an order the menu leaves out, which shows by its own name.
func TestArtistSortName(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(catalog.ArtistSorts()))
	for _, order := range catalog.ArtistSorts() {
		names = append(names, ArtistSortName(order))
	}

	assert.Equal(t, []string{"Name", "Albums", "Recently added"}, names)
	assert.Equal(t, "ArtistSort(99)", ArtistSortName(catalog.ArtistSort(99)))
}
