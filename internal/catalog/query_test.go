// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestErrUnsupportedSort covers the refusal of an order matching errors.ErrUnsupported, which
// callers check to tell a missing feature from a failure.
func TestErrUnsupportedSort(t *testing.T) {
	t.Parallel()

	assert.ErrorIs(t, ErrUnsupportedSort, errors.ErrUnsupported)
}

// TestCheckArtistQuery covers an artist page being refused when it starts before the first artist
// or holds none, and an order that names none being refused. Every order either way passes.
func TestCheckArtistQuery(t *testing.T) {
	t.Parallel()

	for _, sort := range ArtistSorts() {
		require.NoError(t, CheckArtistQuery(ArtistQuery{Offset: 0, Limit: 1, Sort: sort, Reversed: true}), sort.String())
	}

	require.ErrorIs(t, CheckArtistQuery(ArtistQuery{Offset: -1, Limit: 1, Sort: ArtistName, Reversed: false}),
		ErrBadListQuery)
	require.ErrorIs(t, CheckArtistQuery(ArtistQuery{Offset: 0, Limit: 0, Sort: ArtistName, Reversed: false}),
		ErrBadListQuery)
	require.ErrorIs(t, CheckArtistQuery(ArtistQuery{Offset: 0, Limit: 1, Sort: ArtistSort(99), Reversed: false}),
		ErrUnsupportedSort)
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
			name: "reversed", offered: offered, query: PlaylistQuery{Offset: 0, Limit: 1, Sort: PlaylistName, Reversed: true},
			want: nil,
		},
		{
			name: "source order reversed", offered: nil,
			query: PlaylistQuery{Offset: 0, Limit: 1, Sort: PlaylistSourceOrder, Reversed: true}, want: ErrUnsupportedSort,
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
