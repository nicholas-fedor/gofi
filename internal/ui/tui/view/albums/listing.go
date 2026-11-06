// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"iter"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/grid"
)

// Albums returns the albums that have loaded.
//
// Returns:
//   - [iter.Seq][media.Album]: the albums, in the listing's order.
func (s *State) Albums() iter.Seq[media.Album] {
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
// lists them while its artist filter is set. It is the order chosen for an artist's albums when
// the source offers it, and recently added otherwise. The Artists view lists its albums in it
// too.
//
// Returns:
//   - media.AlbumSort: the order.
func (s *State) ArtistOrder() media.AlbumSort {
	return s.order.supported(s.order.artist)
}

// Cursor returns where the cursor is in the listing.
//
// Returns:
//   - int: the cursor's row.
func (s *State) Cursor() int {
	return s.albums.Cursor()
}

// FavoritesOffered reports whether the sort menu offers Favorites only, as it does for every album
// of a source while gofi keeps favorites.
//
// Returns:
//   - bool: whether it does.
func (s *State) FavoritesOffered() bool {
	return s.rt.Favorites != nil && s.artist.Ref == ""
}

// FavoritesOnly reports whether the view lists the active source's favorite albums alone.
//
// Returns:
//   - bool: whether it does.
func (s *State) FavoritesOnly() bool {
	return s.listsFavorites()
}

// Focused returns the row under the cursor as the row the shared keys act on: the track under
// the album detail's cursor while it shows, or the album under the list's or the grid's.
//
// Returns:
//   - view.Row: the row.
//   - bool: whether the cursor is on a loaded row.
func (s *State) Focused() (view.Row, bool) {
	if s.detail != nil {
		row := view.RowOf(favorites.KindTrack)
		list := &s.detail.list

		if list.Pos.Cursor >= len(list.Tracks) {
			return row, false
		}

		row.Track = list.Tracks[list.Pos.Cursor]

		return row, true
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
	if album, ok := s.Detail(); ok {
		return []artwork.Want{detail.Art(&album)}
	}

	if !s.GridOn() {
		return nil
	}

	return grid.Art(s.Shown(area.Width, area.Height))
}

// Crumbs returns the view's place: its title, then the artist while it lists one artist's albums,
// then the album its detail shows.
//
// Returns:
//   - []string: the place.
func (s *State) Crumbs() []string {
	crumbs := []string{Title}

	if artist := s.Artist(); artist.Ref != "" {
		crumbs = append(crumbs, artist.Name)
	}

	if album, ok := s.Detail(); ok {
		crumbs = append(crumbs, album.Title)
	}

	return crumbs
}

// Marked appends the keys of the albums the view holds and, while the album detail shows, of its
// album and its tracks.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the view's.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	keys = view.AlbumKeys(keys, s.Albums())

	album, ok := s.Detail()
	if !ok {
		return keys
	}

	keys = append(keys, favorites.AlbumKey(&album))

	return view.TrackKeys(keys, slices.Values(s.DetailTracks()))
}

// GridSize returns how many cards the grid fits across and down the main panel.
//
// Returns:
//   - cols: the cards across.
//   - rows: the card rows down.
//
//nolint:nonamedreturns // Same-type returns need names.
func (s *State) GridSize() (cols, rows int) {
	return s.grid.Size()
}

// GridOn reports whether the cover grid shows in place of the list.
//
// Returns:
//   - bool: whether it does.
func (s *State) GridOn() bool {
	return s.grid.On()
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

	return s.Load()
}

// Order returns the order the listing uses: the order chosen for it when the active source offers
// that order, and recently added otherwise.
//
// Returns:
//   - media.AlbumSort: the order.
func (s *State) Order() media.AlbumSort {
	return s.order.inUse(s.artist)
}

// Orders returns the orders the active source lists albums in, as the sort menu lists them.
//
// Returns:
//   - []media.AlbumSort: the orders, in menu order, in a new slice.
func (s *State) Orders() []media.AlbumSort {
	return slices.Clone(s.order.offered)
}

// Shown returns the albums of the cards the grid shows in a panel as Draw lays them out. The
// covers load for them. A card whose album is still loading has none yet.
//
// Parameters:
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
//
// Returns:
//   - []media.Album: the loaded albums in view, in order.
func (s *State) Shown(width, height int) []media.Album {
	first, cards := s.grid.Span(width, height, s.albums.Cursor(), s.albums.Bound())
	shown := make([]media.Album, 0, cards)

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
