// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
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

	s.focus = PaneArtists
	row, ok = s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindArtist, row.Kind)
	assert.Equal(t, "Massive Attack", row.Artist.Name)

	s.focus = PaneTracks
	row, ok = s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	assert.Equal(t, "Angel", row.Track.Title)

	s.trackList.Cursor = len(s.tracks)
	_, ok = s.Focused()
	assert.False(t, ok)

	s.focus = Pane(9)
	_, ok = s.Focused()
	assert.False(t, ok)
}

// TestListing covers what the view tells its caller of its listing: the listed source, the
// column in focus, each column's cursor, and the rows that have loaded.
func TestListing(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	assert.Equal(t, "Local", s.Source())
	assert.Equal(t, PaneAlbums, s.Focus())
	assert.Equal(t, designtest.ArtistsArtistRow, s.Cursor(PaneArtists))
	assert.Equal(t, designtest.ArtistsAlbumRow, s.Cursor(PaneAlbums))
	assert.Equal(t, 0, s.Cursor(PaneTracks))
	assert.Len(t, slices.Collect(s.Artists()), paging.DefaultPageSize, "the first page has loaded")
	assert.Len(t, slices.Collect(s.Albums()), 5)
	assert.Equal(t, designtest.MezzanineTracks(), slices.Collect(s.Tracks()))

	fresh, _ := newArtistsTest(t, boardRows, designtest.ArtistsBoard())
	assert.Empty(t, fresh.Source(), "the view lists no source before it first opens")
}
