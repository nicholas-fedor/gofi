// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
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
	assert.Equal(t, media.SortAdded, s.Order())
	assert.Equal(t, media.SortYear, s.ArtistOrder())
	assert.True(t, s.FavoritesOffered())
	assert.False(t, s.FavoritesOnly())
	assert.False(t, s.GridOn())

	orders := s.Orders()
	orders[0] = media.SortRandom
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
