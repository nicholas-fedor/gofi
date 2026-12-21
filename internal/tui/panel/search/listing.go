// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Box returns what the header's search box shows, which is the closed box for a nil view.
//
// Returns:
//   - view.SearchBox: the search input while the view shows, with ScopeZone as its scope's tag, or
//     else the closed box.
func (s *State) Box() view.SearchBox {
	if !s.Showing() {
		return view.SearchBox{Query: "", Scope: "", Kind: "", ScopeTag: nil, Open: false, Typing: false}
	}

	return view.SearchBox{
		Query: s.query, Scope: s.scopeName(), Kind: s.kindName(), ScopeTag: scopeZone{}, Open: true, Typing: s.typing,
	}
}

// Holds reports whether the search has a query and its results, which can show again.
//
// Returns:
//   - bool: whether the search has a query.
func (s *State) Holds() bool {
	return len(s.list.Groups()) > 0
}

// Focused returns the row the shared keys act on, which is the artist, the album, or the track
// under the cursor. A playlist found by a search is no such row.
//
// Returns:
//   - view.Row: the row.
//   - bool: whether the cursor is on such a row.
func (s *State) Focused() (view.Row, bool) {
	if artist, ok := s.list.FocusedArtist(); ok {
		row := view.RowOf(favorites.KindArtist)

		row.Artist = artist

		return row, true
	}

	if album, ok := s.list.FocusedAlbum(); ok {
		row := view.RowOf(favorites.KindAlbum)

		row.Album = album

		return row, true
	}

	if track, ok := s.list.FocusedTrack(); ok {
		row := view.RowOf(favorites.KindTrack)

		row.Track = track

		return row, true
	}

	return view.Row{}, false
}

// Art returns no art tiles, since the Search view shows no cover.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - []artwork.Want: always nil.
func (s *State) Art(layout.Rect) []artwork.Want {
	return nil
}

// Crumbs returns the view's title, its place in the breadcrumb.
//
// Returns:
//   - []string: the title.
func (s *State) Crumbs() []string {
	return []string{Title}
}

// Marked appends the keys of the albums and then of the tracks in the results, group by group.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the results'.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	groups := s.list.Groups()

	for i := range groups {
		keys = view.AlbumKeys(keys, slices.Values(groups[i].Results.Albums))
	}

	for i := range groups {
		keys = view.TrackKeys(keys, slices.Values(groups[i].Results.Tracks))
	}

	return keys
}

// Menu reports whether the view shows an open menu, which the Search view never does.
//
// Returns:
//   - bool: always false.
func (s *State) Menu() bool {
	return false
}

// Showing reports whether the view shows in place of the open view, as a nil view does not.
//
// Returns:
//   - bool: whether the view shows.
func (s *State) Showing() bool {
	return s != nil && s.shown
}

// Typing reports whether the view shows with its input in focus, so it takes every key that types,
// as a nil view does not.
//
// Returns:
//   - bool: whether the input has focus.
func (s *State) Typing() bool {
	return s.Showing() && s.typing
}
