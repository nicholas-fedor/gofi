// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"iter"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Albums returns the albums that have loaded.
//
// Returns:
//   - [iter.Seq][sources.Album]: the albums, in the listing's order.
func (s *State) Albums() iter.Seq[sources.Album] {
	return s.albums.All()
}

// Artist returns the artist whose albums the view lists.
//
// Returns:
//   - Artist: the artist, or the zero filter while the view lists every album.
func (s *State) Artist() Artist {
	return s.artist
}

// ArtistOrder returns the order one artist's albums list in on the active source, as the view
// lists them while its artist filter is set: the order chosen for an artist's albums when the
// source offers it, and recently added otherwise. The Artists view lists its albums in it too.
//
// Returns:
//   - sources.AlbumSort: the order.
func (s *State) ArtistOrder() sources.AlbumSort {
	return s.order.supported(s.order.artist)
}

// Cursor returns where the cursor is in the listing.
//
// Returns:
//   - int: the cursor's row.
func (s *State) Cursor() int {
	return s.list.Cursor
}

// FavoritesOffered reports whether the sort menu offers Favorites only, as it does for every album
// of a source while gofi keeps favorites.
//
// Returns:
//   - bool: whether it does.
func (s *State) FavoritesOffered() bool {
	return s.deps.Favorites != nil && s.artist.Ref == ""
}

// FavoritesOnly reports whether the view lists the active source's favorite albums alone.
//
// Returns:
//   - bool: whether it does.
func (s *State) FavoritesOnly() bool {
	return s.listsFavorites()
}

// Focused returns the album under the cursor.
//
// Returns:
//   - sources.Album: the album.
//   - bool: whether the cursor is on a loaded album.
func (s *State) Focused() (sources.Album, bool) {
	return s.albums.Row(s.list.Cursor)
}

// GridSize returns how many cards the grid fits across and down the main panel.
//
// Returns:
//   - cols: the cards across.
//   - rows: the card rows down.
//
//nolint:nonamedreturns // Same-type returns need names.
func (s *State) GridSize() (cols, rows int) {
	return s.grid.size.cols, s.grid.size.rows
}

// GridOn reports whether the cover grid shows in place of the list.
//
// Returns:
//   - bool: whether it does.
func (s *State) GridOn() bool {
	return s.grid.on
}

// Length returns how many albums the listing holds as far as it knows: its total once a page has
// told it, or else the albums up to the end of the last page that loaded.
//
// Returns:
//   - int: the albums.
//   - bool: whether more may follow, while the total is unknown.
func (s *State) Length() (int, bool) {
	return s.albums.Length()
}

// Order returns the order the listing uses: the order chosen for it when the active source offers
// that order, and recently added otherwise.
//
// Returns:
//   - sources.AlbumSort: the order.
func (s *State) Order() sources.AlbumSort {
	return s.order.inUse(s.artist)
}

// Orders returns the orders the active source lists albums in, as the sort menu lists them.
//
// Returns:
//   - []sources.AlbumSort: the orders, in menu order, in a new slice.
func (s *State) Orders() []sources.AlbumSort {
	return slices.Clone(s.order.offered)
}

// Shown returns the albums of the cards the grid shows in a panel, as Draw lays them out, for the
// covers to load. A card whose album is still loading has none yet.
//
// Parameters:
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
//
// Returns:
//   - []sources.Album: the loaded albums in view, in order.
func (s *State) Shown(width, height int) []sources.Album {
	first, cards := s.grid.Span(width, height, s.list.Cursor, s.albums.Bound())
	shown := make([]sources.Album, 0, cards)

	for i := first; i < first+cards; i++ {
		if album, ok := s.albums.Row(i); ok {
			shown = append(shown, album)
		}
	}

	return shown
}

// Source returns the display name of the listed source, such as "Local".
//
// Returns:
//   - string: the name, or "" while there is no active source.
func (s *State) Source() string {
	return s.source
}
