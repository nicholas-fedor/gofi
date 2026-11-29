// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestFocused covers the row under the cursor of the column in focus: an album, then an artist,
// then a track. There is none past a column's end or in a column the view does not have.
func TestFocused(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindAlbum, row.Kind)
	assert.Equal(t, "Mezzanine", row.Album.Title)

	s.focus = paneArtists
	row, ok = s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindArtist, row.Kind)
	assert.Equal(t, "Massive Attack", row.Artist.Name)

	s.focus = paneTracks
	row, ok = s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	assert.Equal(t, "Angel", row.Track.Title)

	s.trackList.Cursor = len(s.tracks)
	_, ok = s.Focused()
	assert.False(t, ok)

	s.focus = pane(9)
	_, ok = s.Focused()
	assert.False(t, ok)
}

// TestListing covers what the view tells its caller of its listing: the listed source, the
// column in focus, each column's cursor, and the rows that have loaded.
func TestListing(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	assert.Equal(t, "Local", s.source)
	assert.Equal(t, paneAlbums, s.focus)
	assert.Equal(t, library.ArtistsArtistRow, s.position(paneArtists).Cursor)
	assert.Equal(t, library.ArtistsAlbumRow, s.position(paneAlbums).Cursor)
	assert.Equal(t, 0, s.position(paneTracks).Cursor)
	assert.Len(t, slices.Collect(s.artists.All()), catalog.DefaultPageSize, "the first page has loaded")
	assert.Len(t, slices.Collect(s.albums.All()), 5)
	assert.Equal(t, library.MezzanineTracks(), s.tracks)

	fresh, _ := newArtistsTest(t, boardRows, library.ArtistsBoard())
	assert.Empty(t, fresh.source, "the view lists no source before it first opens")
}

// TestMarked covers the keys the view asks the favorites about: its artists, the picked artist's
// albums and the picked album's tracks, each by its kind's key.
func TestMarked(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	listed := slices.Collect(s.artists.All())
	albums := slices.Collect(s.albums.All())
	tracks := s.tracks

	keys := s.Marked(nil)
	require.Len(t, keys, len(listed)+len(albums)+len(tracks))
	assert.Equal(t, favorites.ArtistKey(&listed[0]), keys[0])
	assert.Equal(t, favorites.AlbumKey(&albums[0]), keys[len(listed)])
	assert.Equal(t, favorites.TrackKey(tracks[0].Source, tracks[0].Ref), keys[len(listed)+len(albums)])
	assert.Nil(t, s.Art(layout.Rect{}), "the view shows no cover")
}
