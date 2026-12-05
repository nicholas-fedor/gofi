// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

// TestCheckTrackQuery covers a track page being refused when it starts before the first track or
// holds none, and an order that names none being refused. Every order either way passes.
func TestCheckTrackQuery(t *testing.T) {
	t.Parallel()

	for _, sort := range TrackSorts() {
		require.NoError(t, CheckTrackQuery(TrackQuery{Offset: 0, Limit: 1, Sort: sort, Reversed: true}), sort.String())
	}

	require.ErrorIs(t, CheckTrackQuery(TrackQuery{Offset: -1, Limit: 1, Sort: TrackTitle, Reversed: false}),
		ErrBadListQuery)
	require.ErrorIs(t, CheckTrackQuery(TrackQuery{Offset: 0, Limit: 0, Sort: TrackTitle, Reversed: false}),
		ErrBadListQuery)
	require.ErrorIs(t, CheckTrackQuery(TrackQuery{Offset: 0, Limit: 1, Sort: TrackSort(99), Reversed: false}),
		ErrUnsupportedSort)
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

// TestCheckPlaylistQuery covers a playlist page being refused when it starts before the first
// playlist or holds none, and an order the source does not offer being refused. A source that
// offers no order lists in its own order alone.
func TestCheckPlaylistQuery(t *testing.T) {
	t.Parallel()

	offered := []PlaylistSort{PlaylistAdded, PlaylistName}

	// tests lists each query with the orders offered and the refusal it should meet.
	tests := []struct {
		// want is the refusal, or nil.
		want error
		// name names the case.
		name string
		// offered is the orders the source offers.
		offered []PlaylistSort
		// query is the page.
		query PlaylistQuery
	}{
		{name: "offered", offered: offered, query: PlaylistQuery{Offset: 0, Limit: 1, Sort: PlaylistName}, want: nil},
		{
			name: "negative offset", offered: offered, query: PlaylistQuery{Offset: -1, Limit: 1, Sort: PlaylistName},
			want: ErrBadListQuery,
		},
		{
			name: "no limit", offered: offered, query: PlaylistQuery{Offset: 0, Limit: 0, Sort: PlaylistName},
			want: ErrBadListQuery,
		},
		{
			name: "not offered", offered: offered, query: PlaylistQuery{Offset: 0, Limit: 1, Sort: PlaylistTracks},
			want: ErrUnsupportedSort,
		},
		{
			name: "no order", offered: offered, query: PlaylistQuery{Offset: 0, Limit: 1, Sort: 0},
			want: ErrUnsupportedSort,
		},
		{
			name: "none offered", offered: nil, query: PlaylistQuery{Offset: 0, Limit: 1, Sort: PlaylistSourceOrder},
			want: nil,
		},
		{
			name: "none offered by name", offered: nil, query: PlaylistQuery{Offset: 0, Limit: 1, Sort: PlaylistName},
			want: ErrUnsupportedSort,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := CheckPlaylistQuery(tt.query, tt.offered)
			if tt.want == nil {
				assert.NoError(t, err)

				return
			}

			assert.ErrorIs(t, err, tt.want)
		})
	}
}

// TestDecadeOf covers the decade a year falls in, from its first year to its last.
func TestDecadeOf(t *testing.T) {
	t.Parallel()

	for year, want := range map[int]int{1990: 1990, 1998: 1990, 1999: 1990, 2000: 2000, 0: 0} {
		assert.Equal(t, want, DecadeOf(year), "%+v", year)
	}
}
