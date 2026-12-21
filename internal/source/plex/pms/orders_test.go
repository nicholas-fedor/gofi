// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestAlbumOrderReversed covers each album order's sort parameter run the other way: the first
// field takes the other direction and the tiebreaks stay, except for the random order, which is
// refused.
func TestAlbumOrderReversed(t *testing.T) {
	t.Parallel()

	for sort, want := range map[catalog.AlbumSort]string{
		catalog.SortAdded: "addedAt", catalog.SortName: "titleSort:desc",
		catalog.SortArtist: "artist.titleSort:desc,album.titleSort,album.index,album.id,album.originallyAvailableAt",
		catalog.SortYear:   "year:desc,titleSort", catalog.SortPlays: "viewCount",
	} {
		got, err := albumOrder(&catalog.AlbumQuery{
			Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: sort, Reversed: true,
		})
		require.NoError(t, err, sort.String())
		assert.Equal(t, want, got, sort.String())
	}

	_, err := albumOrder(&catalog.AlbumQuery{
		Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: catalog.SortRandom, Reversed: true,
	})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
}

// TestTrackOrder covers each track order's sort parameter either way. Run the other way, the first
// field takes the other direction and the tiebreaks stay. A value that is not a track order is
// refused.
func TestTrackOrder(t *testing.T) {
	t.Parallel()

	// tests lists each order with the sort parameter it sends each way.
	tests := []struct {
		// forward is the parameter of the order run its own way.
		forward string
		// backward is the parameter of the order run the other way.
		backward string
		// sort is the order.
		sort catalog.TrackSort
	}{
		{
			sort: catalog.TrackArtist,
			forward: "artist.titleSort,album.titleSort,album.year,track.absoluteIndex,track.index,track.titleSort," +
				"track.id",
			backward: "artist.titleSort:desc,album.titleSort,album.year,track.absoluteIndex,track.index," +
				"track.titleSort,track.id",
		},
		{sort: catalog.TrackTitle, forward: "track.titleSort,track.id", backward: "track.titleSort:desc,track.id"},
		{
			sort:     catalog.TrackAlbum,
			forward:  "album.titleSort,track.absoluteIndex,track.index,track.id",
			backward: "album.titleSort:desc,track.absoluteIndex,track.index,track.id",
		},
		{sort: catalog.TrackAdded, forward: "track.addedAt:desc,track.id", backward: "track.addedAt,track.id"},
		{sort: catalog.TrackLength, forward: "track.duration,track.id", backward: "track.duration:desc,track.id"},
	}

	for _, tt := range tests {
		got, err := trackOrder(&catalog.TrackQuery{Offset: 0, Limit: 1, Sort: tt.sort, Reversed: false})
		require.NoError(t, err, tt.sort.String())
		assert.Equal(t, tt.forward, got, tt.sort.String())

		got, err = trackOrder(&catalog.TrackQuery{Offset: 0, Limit: 1, Sort: tt.sort, Reversed: true})
		require.NoError(t, err, tt.sort.String())
		assert.Equal(t, tt.backward, got, tt.sort.String())
	}

	_, err := trackOrder(&catalog.TrackQuery{Offset: 0, Limit: 1, Sort: catalog.TrackSort(99), Reversed: false})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
}

// TestArtistOrder covers the artist orders the server lists in, by sort title and by when it added
// each, either way, and the album count order it cannot list in.
func TestArtistOrder(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		// want is the sort parameter.
		want string
		// query is the order asked for.
		query catalog.ArtistQuery
	}{
		{want: "titleSort", query: catalog.ArtistQuery{Sort: catalog.ArtistName}},
		{want: "titleSort:desc", query: catalog.ArtistQuery{Sort: catalog.ArtistName, Reversed: true}},
		{want: "addedAt:desc", query: catalog.ArtistQuery{Sort: catalog.ArtistAdded}},
		{want: "addedAt", query: catalog.ArtistQuery{Sort: catalog.ArtistAdded, Reversed: true}},
	} {
		got, err := artistOrder(&tt.query)
		require.NoError(t, err)
		assert.Equal(t, tt.want, got)
	}

	_, err := artistOrder(&catalog.ArtistQuery{Sort: catalog.ArtistAlbums})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
}

// TestPlaylistOrder covers the playlist orders the server sorts, by when it added each, by title,
// and by its latest change, either way, and the count order it cannot sort playlists in.
func TestPlaylistOrder(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		// want is the sort parameter.
		want string
		// query is the order asked for.
		query catalog.PlaylistQuery
	}{
		{want: "addedAt:desc", query: catalog.PlaylistQuery{Sort: catalog.PlaylistAdded}},
		{want: "addedAt", query: catalog.PlaylistQuery{Sort: catalog.PlaylistAdded, Reversed: true}},
		{want: "titleSort:desc", query: catalog.PlaylistQuery{Sort: catalog.PlaylistName, Reversed: true}},
		{want: "updatedAt:desc", query: catalog.PlaylistQuery{Sort: catalog.PlaylistChanged}},
		{want: "updatedAt", query: catalog.PlaylistQuery{Sort: catalog.PlaylistChanged, Reversed: true}},
	} {
		got, err := playlistOrder(&tt.query)
		require.NoError(t, err)
		assert.Equal(t, tt.want, got)
	}

	_, err := playlistOrder(&catalog.PlaylistQuery{Sort: catalog.PlaylistTracks})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
}
