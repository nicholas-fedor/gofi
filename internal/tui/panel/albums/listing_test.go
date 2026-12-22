// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	widget "github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestListing covers what the caller reads of the view:
//   - its albums, and the album under the cursor.
//   - the listing's length.
//   - the source's name and orders.
//   - the orders in use.
func TestListing(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	assert.Len(t, slices.Collect(s.albums.All()), 100, "the first page loaded")

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindAlbum, row.Kind)
	assert.Equal(t, "Moon Safari", row.Album.Title)
	assert.Equal(t, library.AlbumsCursor, s.albums.Cursor())

	length, more := s.albums.Length()
	assert.Equal(t, library.AlbumsCount, length)
	assert.False(t, more)

	assert.Equal(t, "Local", s.source)
	assert.Equal(t, catalog.SortAdded, s.order.inUse(s.artist))
	assert.Equal(t, catalog.SortYear, s.ArtistOrder())
	assert.True(t, s.favoritesOffered())
	assert.False(t, s.listsFavorites())
	assert.False(t, s.grid.On())

	assert.Equal(t, localSorts(), s.order.all.Menu())

	s.filter(listedArtist{Ref: "ar-1", Name: "Air"})
	assert.False(t, s.favoritesOffered(), "one artist's albums list in an order alone")
}

// openedDetail returns the Albums view of the local files with the album detail of the board's
// album open and its tracks loaded.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *State: the view.
func openedDetail(t *testing.T) *State {
	t.Helper()

	s, _ := newState(t, &library.AlbumsBrowser{Tracks: library.DetailTracks()}, nil)
	album := library.DetailAlbum()

	_, ok := s.Update(s.detail.Open(&album, "")())
	require.True(t, ok)
	require.True(t, s.detail.Showing())
	require.Len(t, s.detail.Marked(nil), 1+len(library.DetailTracks()), "the album's tracks landed")

	return s
}

// TestMarked covers the keys the view looks up among the favorites, which are its albums and, while
// the album detail shows, those of the detail's album and its tracks.
func TestMarked(t *testing.T) {
	t.Parallel()

	s := openedDetail(t)
	album := library.DetailAlbum()
	tracks := library.DetailTracks()
	listed := len(slices.Collect(s.albums.All()))

	keys := s.Marked(nil)
	require.Len(t, keys, listed+1+len(tracks))
	assert.Equal(t, favorites.AlbumKey(&album), keys[listed])
	assert.Equal(t, favorites.TrackKey(tracks[0].Source, tracks[0].Ref), keys[listed+1])

	s.detail.Close()
	assert.Len(t, s.Marked(nil), listed, "a closed detail asks about the albums alone")
}

// TestPlace covers the view's art and breadcrumb:
//   - while the detail shows, the detail's cover and the album after the title.
//   - while the grid shows, the cards' covers.
//   - an empty set of covers while the list shows.
//   - while the view lists one artist's albums, the artist's name.
func TestPlace(t *testing.T) {
	t.Parallel()

	area := panel(fullWidth, 29)
	s := openedDetail(t)
	album := library.DetailAlbum()

	assert.Equal(t, []artwork.Want{widget.Art(album.Source, album.Ref)}, s.Art(area))
	assert.Equal(t, []string{title, album.Title}, s.Crumbs())

	s.detail.Close()
	assert.Nil(t, s.Art(area), "the list shows no cover")
	assert.Equal(t, []string{title}, s.Crumbs())

	s.filter(listedArtist{Ref: "ar-1", Name: "Massive Attack"})
	assert.Equal(t, []string{title, "Massive Attack"}, s.Crumbs())

	grid, _ := boardState(t)
	_, ok := grid.Key(keymap.ViewToggle, "")
	require.True(t, ok)
	assert.Len(t, grid.Art(area), 30, "one cover per card in view and in the two screens after it")
}
