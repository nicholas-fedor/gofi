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

// TestTrackOrder covers each track order either way, which ends with its tiebreak by name and, run
// the other way, flips only its first field. A value that is not an order is refused.
func TestTrackOrder(t *testing.T) {
	t.Parallel()

	// tests lists each order with the SortBy it sends and its SortOrder each way.
	tests := []struct {
		// sortBy is the SortBy parameter.
		sortBy string
		// forward is the SortOrder of the order run its own way.
		forward string
		// backward is the SortOrder of the order run the other way.
		backward string
		// sort is the order.
		sort catalog.TrackSort
	}{
		{
			sort: catalog.TrackArtist, sortBy: "AlbumArtist,Album,ParentIndexNumber,IndexNumber,SortName",
			forward:  "Ascending,Ascending,Ascending,Ascending,Ascending",
			backward: "Descending,Ascending,Ascending,Ascending,Ascending",
		},
		{sort: catalog.TrackTitle, sortBy: "SortName", forward: "Ascending", backward: "Descending"},
		{
			sort: catalog.TrackAlbum, sortBy: "Album,ParentIndexNumber,IndexNumber,SortName",
			forward: "Ascending,Ascending,Ascending,Ascending", backward: "Descending,Ascending,Ascending,Ascending",
		},
		{
			sort: catalog.TrackAdded, sortBy: "DateCreated,SortName", forward: "Descending,Ascending",
			backward: "Ascending,Ascending",
		},
		{
			sort: catalog.TrackLength, sortBy: "Runtime,SortName", forward: "Ascending,Ascending",
			backward: "Descending,Ascending",
		},
	}

	for _, tt := range tests {
		sortBy, sortOrder, err := trackOrder(&catalog.TrackQuery{Offset: 0, Limit: 1, Sort: tt.sort, Reversed: false})
		require.NoError(t, err, tt.sort.String())
		assert.Equal(t, tt.sortBy, sortBy, tt.sort.String())
		assert.Equal(t, tt.forward, sortOrder, tt.sort.String())

		_, sortOrder, err = trackOrder(&catalog.TrackQuery{Offset: 0, Limit: 1, Sort: tt.sort, Reversed: true})
		require.NoError(t, err, tt.sort.String())
		assert.Equal(t, tt.backward, sortOrder, tt.sort.String())
	}

	_, _, err := trackOrder(&catalog.TrackQuery{Offset: 0, Limit: 1, Sort: catalog.TrackSort(99), Reversed: false})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
}

// TestArtistOrder covers the artist orders the server lists in, by name and by when it added each,
// either way, and the album count order it cannot list in.
func TestArtistOrder(t *testing.T) {
	t.Parallel()

	sortBy, sortOrder, err := artistOrder(&catalog.ArtistQuery{Offset: 0, Limit: 1, Sort: catalog.ArtistName})
	require.NoError(t, err)
	assert.Equal(t, []string{"SortName", "Ascending"}, []string{sortBy, sortOrder})

	_, sortOrder, err = artistOrder(&catalog.ArtistQuery{Offset: 0, Limit: 1, Sort: catalog.ArtistName, Reversed: true})
	require.NoError(t, err)
	assert.Equal(t, "Descending", sortOrder)

	sortBy, sortOrder, err = artistOrder(&catalog.ArtistQuery{Offset: 0, Limit: 1, Sort: catalog.ArtistAdded})
	require.NoError(t, err)
	assert.Equal(t, []string{"DateCreated,SortName", "Descending,Ascending"}, []string{sortBy, sortOrder})

	_, sortOrder, err = artistOrder(&catalog.ArtistQuery{Offset: 0, Limit: 1, Sort: catalog.ArtistAdded, Reversed: true})
	require.NoError(t, err)
	assert.Equal(t, "Ascending,Ascending", sortOrder)

	_, _, err = artistOrder(&catalog.ArtistQuery{Offset: 0, Limit: 1, Sort: catalog.ArtistAlbums})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
}

// TestPlaylistOrder covers the playlist orders the server sorts, the newest first and by name,
// either way, and the orders it cannot sort playlists in.
func TestPlaylistOrder(t *testing.T) {
	t.Parallel()

	sortBy, sortOrder, err := playlistOrder(&catalog.PlaylistQuery{Sort: catalog.PlaylistAdded, Reversed: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"DateCreated,SortName", "Ascending,Ascending"}, []string{sortBy, sortOrder})

	_, sortOrder, err = playlistOrder(&catalog.PlaylistQuery{Sort: catalog.PlaylistName, Reversed: true})
	require.NoError(t, err)
	assert.Equal(t, "Descending", sortOrder)

	_, _, err = playlistOrder(&catalog.PlaylistQuery{Sort: catalog.PlaylistTracks})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
}
