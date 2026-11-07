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
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestListing covers what the caller reads of the view: its albums, the album under the cursor,
// the listing's length, the source's name and orders, and the orders in use.
func TestListing(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	assert.Len(t, slices.Collect(s.Albums()), 100, "the first page loaded")

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindAlbum, row.Kind)
	assert.Equal(t, "Moon Safari", row.Album.Title)
	assert.Equal(t, designtest.AlbumsCursor, s.Cursor())

	length, more := s.Length()
	assert.Equal(t, designtest.AlbumsCount, length)
	assert.False(t, more)

	assert.Equal(t, "Local", s.Source())
	assert.Equal(t, catalog.SortAdded, s.Order())
	assert.Equal(t, catalog.SortYear, s.ArtistOrder())
	assert.True(t, s.FavoritesOffered())
	assert.False(t, s.FavoritesOnly())
	assert.False(t, s.GridOn())

	orders := s.Orders()
	orders[0] = catalog.SortRandom
	assert.Equal(t, localSorts(), s.Orders(), "the orders are a copy")

	s.Filter(Artist{Ref: "ar-1", Name: "Air"})
	assert.False(t, s.FavoritesOffered(), "one artist's albums list in an order alone")
}

// TestShown covers the albums of the cards the grid shows in a panel, for their covers. It
// leaves out the cards whose albums have not loaded.
func TestShown(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	shown := s.Shown(fullWidth, fullHeight)
	require.Len(t, shown, 10)
	assert.Equal(t, "Mezzanine", shown[0].Title)

	s.albums.Point(100)

	assert.Len(t, s.Shown(fullWidth, fullHeight), 5, "the cards of the second page have not loaded")

	cols, rows := s.GridSize()
	assert.Equal(t, 5, cols)
	assert.Equal(t, 2, rows)
}

// openedDetail returns the Albums view of the local files with the album detail of the board's
// album open and its tracks landed.
func openedDetail(t *testing.T) *State {
	t.Helper()

	s, _ := newState(t, &designtest.AlbumsBrowser{Tracks: designtest.DetailTracks()}, nil)
	album := designtest.DetailAlbum()

	_, ok := s.Update(s.detail.Open(&album)())
	require.True(t, ok)
	require.Len(t, s.detail.Tracks(), len(designtest.DetailTracks()))

	return s
}

// TestMarked covers the keys the view asks the favorites about: its albums, then while the album
// detail shows, the detail's album and its tracks.
func TestMarked(t *testing.T) {
	t.Parallel()

	s := openedDetail(t)
	album := designtest.DetailAlbum()
	tracks := designtest.DetailTracks()
	listed := len(slices.Collect(s.Albums()))

	keys := s.Marked(nil)
	require.Len(t, keys, listed+1+len(tracks))
	assert.Equal(t, favorites.AlbumKey(&album), keys[listed])
	assert.Equal(t, favorites.TrackKey(tracks[0].Source, tracks[0].Ref), keys[listed+1])

	s.detail.Close()
	assert.Len(t, s.Marked(nil), listed, "a closed detail asks about the albums alone")
}

// TestPlace covers the view's art and breadcrumb: the detail's cover and the album after the title
// while the detail shows, the cards' covers while the grid shows, none while the list shows, and an
// artist's name while the view lists one artist's albums.
func TestPlace(t *testing.T) {
	t.Parallel()

	area := panelRect(fullWidth, 29)
	s := openedDetail(t)
	album := designtest.DetailAlbum()

	assert.Equal(t, []artwork.Want{widget.Art(&album)}, s.Art(area))
	assert.Equal(t, []string{Title, album.Title}, s.Crumbs())

	s.detail.Close()
	assert.Nil(t, s.Art(area), "the list shows no cover")
	assert.Equal(t, []string{Title}, s.Crumbs())

	s.Filter(Artist{Ref: "ar-1", Name: "Massive Attack"})
	assert.Equal(t, []string{Title, "Massive Attack"}, s.Crumbs())

	grid, _ := boardState(t)
	_, ok := grid.Key(keymap.ViewToggle, "")
	require.True(t, ok)
	assert.Len(t, grid.Art(area), len(grid.Shown(area.Width, area.Height)), "one cover per card")
}
