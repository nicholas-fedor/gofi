// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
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
		{want: "genre", sort: SortGenre},
		{want: "tracks", sort: SortTracks},
		{want: "length", sort: SortLength},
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

// TestTrackSortString covers the name of every track order in menu order, the zero value listing
// by artist, and a value that names none.
func TestTrackSortString(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(TrackSorts()))
	for _, sort := range TrackSorts() {
		names = append(names, sort.String())
	}

	assert.Equal(t, []string{"artist", "title", "album", "added", "length"}, names)
	assert.Equal(t, TrackArtist, TrackQuery{}.Sort)
	assert.Equal(t, "TrackSort(99)", TrackSort(99).String())
}

// TestPlaylistSortString covers the name of every playlist order, and of a value that names none.
func TestPlaylistSortString(t *testing.T) {
	t.Parallel()

	// tests lists each order and its name.
	tests := []struct {
		// want is the name.
		want string
		// sort is the order.
		sort PlaylistSort
	}{
		{want: "source", sort: PlaylistSourceOrder},
		{want: "added", sort: PlaylistAdded},
		{want: "name", sort: PlaylistName},
		{want: "changed", sort: PlaylistChanged},
		{want: "tracks", sort: PlaylistTracks},
		{want: "PlaylistSort(0)", sort: PlaylistSort(0)},
		{want: "PlaylistSort(99)", sort: PlaylistSort(99)},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.sort.String())
		})
	}
}

// TestArtistSortString covers the name of every artist order in menu order, the zero value
// listing by name, and a value that names none.
func TestArtistSortString(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(ArtistSorts()))
	for _, sort := range ArtistSorts() {
		names = append(names, sort.String())
	}

	assert.Equal(t, []string{"name", "albums", "added"}, names)
	assert.Equal(t, ArtistName, ArtistQuery{}.Sort)
	assert.Equal(t, "ArtistSort(99)", ArtistSort(99).String())
}
