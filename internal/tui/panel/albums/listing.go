// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// ArtistOrder returns the order one artist's albums list in on the active source, as the view
// lists them while its artist filter is set. It is the order chosen for an artist's albums when
// the source offers it, and recently added otherwise. The Artists view lists its albums in it
// too.
//
// Returns:
//   - catalog.AlbumSort: the order.
func (s *State) ArtistOrder() catalog.AlbumSort {
	return s.order.artist.InUse()
}

// Focused returns the row under the cursor as the row the shared keys act on: the track under
// the album detail's cursor while it shows, or the album under the list's or the grid's.
//
// Returns:
//   - view.Row: the row.
//   - bool: whether the cursor is on a loaded row.
func (s *State) Focused() (view.Row, bool) {
	if s.detail.Showing() {
		return s.detail.Focused()
	}

	row := view.RowOf(favorites.KindAlbum)
	album, ok := s.albums.Focused()

	row.Album = album

	return row, ok
}

// Art returns the art tiles the view shows in area: the cover of the album detail while it shows,
// or else the covers of the grid's cards while the grid shows.
//
// Parameters:
//   - area: the main panel, border included.
//
// Returns:
//   - []artwork.Want: the tiles, or nil while the list shows.
func (s *State) Art(area layout.Rect) []artwork.Want {
	if s.detail.Showing() {
		return s.detail.Art()
	}

	if !s.grid.On() {
		return nil
	}

	return grid.Art(&s.grid, s.albums, area, albumCover)
}

// Crumbs returns the view's place: its title, then the artist, the genre or the decade while it
// lists their albums, then the album its detail shows.
//
// Returns:
//   - []string: the place.
func (s *State) Crumbs() []string {
	crumbs := []string{title}

	if s.artist.Ref != "" {
		crumbs = append(crumbs, s.artist.Name)
	}

	if s.shelf.filtered() {
		crumbs = append(crumbs, s.shelf.crumb())
	}

	if album, ok := s.detail.Album(); ok {
		crumbs = append(crumbs, album.Title)
	}

	return crumbs
}

// Marked appends the keys of the loaded albums near the ones the view shows and, while the album
// detail shows, of its album and its tracks.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the view's.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	keys = view.AlbumKeys(keys, s.albums.Near())

	if !s.detail.Showing() {
		return keys
	}

	return s.detail.Marked(keys)
}

// Picked returns the tracks the user picked in the album detail, which the shared keys act on.
//
// Returns:
//   - []view.Row: the rows of the tracks, or nil while the detail shows none picked or the list of
//     albums shows.
func (s *State) Picked() []view.Row {
	if !s.detail.Showing() {
		return nil
	}

	return s.detail.Picked()
}

// Menu reports whether a menu of the panel's pickers shows.
//
// Returns:
//   - bool: whether the source or the sort menu shows.
func (s *State) Menu() bool {
	return s.pickers.Menu()
}

// Typing reports whether a field of the view has the focus, which the Albums view never has, since
// it shows no field.
//
// Returns:
//   - bool: always false.
func (s *State) Typing() bool {
	return false
}

// Open readies the view as its tab shows, with the menus closed: it asks for the albums missing
// around the cursor.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) Open() tea.Cmd {
	s.pickers.Close()

	return s.load()
}

// favoritesOffered reports whether the top border offers the favorites toggle, as it does for every
// album of a source while gofi keeps favorites.
//
// Returns:
//   - bool: whether it does.
func (s *State) favoritesOffered() bool {
	return s.rt.Favorites != nil && s.artist.Ref == ""
}

// albumCover returns the key of an album's source and its ref, which name its cover there.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - source: the source's key.
//   - ref: the row's ref.
//
//nolint:nonamedreturns // Same-type returns need names.
func albumCover(row *catalog.Album) (source, ref string) {
	return row.Source, row.Ref
}
