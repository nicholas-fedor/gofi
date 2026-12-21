// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sorts is the sort side of the Artists view's pickers. Its menu offers the orders the active
// source offers, or by name alone.
type sorts struct {
	// state is the view.
	state *State
}

// The Artists view's orders serve its pickers.
var _ menu.Sorts = sorts{state: nil}

// Focused returns the row under the cursor of the column in focus as the row the shared keys act
// on, which is an artist, an album, or a track.
//
// Returns:
//   - view.Row: the row.
//   - bool: whether the cursor is on a loaded row.
func (s *State) Focused() (view.Row, bool) {
	switch s.focus {
	case paneArtists:
		row := view.RowOf(favorites.KindArtist)
		artist, ok := s.artists.Focused()

		row.Artist = artist

		return row, ok
	case paneAlbums:
		row := view.RowOf(favorites.KindAlbum)
		album, ok := s.albums.Focused()

		row.Album = album

		return row, ok
	case paneTracks:
		if s.trackList.Cursor >= len(s.tracks) {
			return view.Row{}, false
		}

		row := view.RowOf(favorites.KindTrack)

		row.Track = s.tracks[s.trackList.Cursor]

		return row, true
	default:
		return view.Row{}, false
	}
}

// Art returns no art tiles, since the Artists view shows no cover.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - []artwork.Want: always nil.
func (s *State) Art(layout.Rect) []artwork.Want {
	return nil
}

// Marked appends the keys of the view's rows. Those are the loaded artists and albums near the ones
// their columns show, and the picked album's tracks.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the view's.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	for artist := range s.artists.Near() {
		keys = append(keys, favorites.ArtistKey(&artist))
	}

	return view.TrackKeys(view.AlbumKeys(keys, s.albums.Near()), slices.Values(s.tracks))
}

// Menu reports whether a menu of the panel's pickers shows.
//
// Returns:
//   - bool: whether the source or the sort menu shows.
func (s *State) Menu() bool {
	return s.pickers.Menu()
}

// Typing reports whether a field of the view has the focus, which the Artists view never has, since
// it shows no field.
//
// Returns:
//   - bool: always false.
func (s *State) Typing() bool {
	return false
}

// InUse returns the entry the view lists in, the order in use.
//
// Returns:
//   - int: the entry.
func (o sorts) InUse() int {
	return max(slices.Index(o.state.order.Menu(), o.state.order.InUse()), 0)
}

// Names returns the sort menu's entries, the orders the source offers.
//
// Returns:
//   - []string: the entries, or nil while the menu would offer the order in use alone.
func (o sorts) Names() []string {
	orders := o.state.order.Menu()
	if len(orders) == 1 {
		return nil
	}

	names := make([]string, 0, len(orders))
	for _, order := range orders {
		names = append(names, caption.ArtistSortName(order))
	}

	return names
}

// Rule returns no entry a rule shows above, since the menu offers orders alone.
//
// Returns:
//   - int: 0.
func (sorts) Rule() int {
	return 0
}

// Sort lists the artists in the order chosen.
//
// Parameters:
//   - at: the entry chosen.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the listing stays the same.
func (o sorts) Sort(at int) tea.Cmd {
	orders := o.state.order.Menu()
	if at >= len(orders) {
		return nil
	}

	return o.state.sortBy(orders[at])
}

// sortBy chooses the order the artists list in.
//
// The order stays for the session. Choosing the order in use again runs it the other way, where the
// source lists it so, and another order runs its own way first. When the order or its direction
// changes, the source lists again from the top, with the Artists column in focus.
//
// Parameters:
//   - chosen: the chosen order.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the listing stays the same.
func (s *State) sortBy(chosen catalog.ArtistSort) tea.Cmd {
	if !s.order.Choose(chosen) {
		return nil
	}

	// A listing of no generation is listed again at once, from the source's first artist.
	s.artists.Reset(s.artists.Key(), 0, nil, s.paging)

	return s.Open()
}
