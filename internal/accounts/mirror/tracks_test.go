// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestTracks covers the track listing of a copy:
//   - it lists by artist, title, album and length, either way, a page at a time, with the total.
//   - it refuses to list by when the tracks were added, which a copy does not keep.
//   - a page deep in the listing holds the same tracks as the listing read whole.
//   - each track comes back as the server gave it, with its format, gain and genre.
//   - an album's tracks come by disc and number.
func TestTracks(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	albums := albumsOf(3)
	tracks := tracksOf(albums)
	copied(t, s, server, albums, tracks)

	c := s.Catalog(server)

	for _, sort := range []catalog.TrackSort{catalog.TrackArtist, catalog.TrackTitle, catalog.TrackAlbum, catalog.TrackLength} {
		for _, reversed := range []bool{false, true} {
			whole, err := c.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 500, Sort: sort, Reversed: reversed})
			require.NoError(t, err)
			require.Len(t, whole.Items, len(tracks))
			assert.ElementsMatch(t, tracks, whole.Items)

			page, err := c.Tracks(t.Context(), catalog.TrackQuery{Offset: 20, Limit: 7, Sort: sort, Reversed: reversed})
			require.NoError(t, err)
			assert.Equal(t, len(tracks), page.Total)
			assert.Equal(t, whole.Items[20:27], page.Items, "%v reversed %v", sort, reversed)
		}
	}

	byArtist, err := c.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 3})
	require.NoError(t, err)
	assert.Equal(t, tracks[:3], byArtist.Items, "by artist, album, disc and number")

	byTitle, err := c.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 1, Sort: catalog.TrackTitle})
	require.NoError(t, err)
	assert.Equal(t, "Song 1 of Album 00", byTitle.Items[0].Title)

	ofAlbum, err := c.AlbumTracks(t.Context(), "al-05")
	require.NoError(t, err)
	assert.Equal(t, tracks[15:18], ofAlbum)

	none, err := c.AlbumTracks(t.Context(), "al-missing")
	require.NoError(t, err)
	assert.Empty(t, none)

	_, err = c.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 1, Sort: catalog.TrackAdded})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort, "a copy does not keep when a track was added")
}
