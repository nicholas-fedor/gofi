// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestTracks covers the track listing of a copy:
//   - it lists by artist, title, album, length, and when the server added each track, either way, a
//     page at a time, with the total.
//   - a page deep in the listing has the same tracks as the listing read whole.
//   - each track comes back as the server gave it, with its format, gain, and genre.
//   - an album's tracks come by disc and number.
//   - by when they were added, the newest comes first, or the oldest the other way, and the tracks
//     the server gave no time for come last either way.
func TestTracks(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	albums := albumsOf(3)
	tracks := tracksOf(albums)
	copied(t, s, server, albums, tracks)

	c := s.Catalog(source.Origin{Key: server})

	for _, sort := range catalog.TrackSorts() {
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

	// Every fifth track of the 36 has no time, which leaves 29 with one.
	undated := func(listed []catalog.Track) []catalog.Track { return listed[29:] }

	newest, err := c.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 500, Sort: catalog.TrackAdded})
	require.NoError(t, err)
	assert.Equal(t, tracks[35], newest.Items[0], "the track the server added last comes first")
	assert.Equal(t, tracks[0], newest.Items[28])

	oldest, err := c.Tracks(t.Context(), catalog.TrackQuery{
		Offset: 0, Limit: 500, Sort: catalog.TrackAdded, Reversed: true,
	})
	require.NoError(t, err)
	assert.Equal(t, tracks[0], oldest.Items[0], "the other way, the track the server added first does")
	assert.Equal(t, tracks[35], oldest.Items[28])

	for _, listed := range [][]catalog.Track{undated(newest.Items), undated(oldest.Items)} {
		assert.ElementsMatch(t, []catalog.Track{
			tracks[4], tracks[9], tracks[14], tracks[19], tracks[24], tracks[29], tracks[34],
		}, listed, "the tracks without a time come last either way")
	}

	_, err = c.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 1, Sort: catalog.TrackSort(99)})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort, "a value that names no order")
}
