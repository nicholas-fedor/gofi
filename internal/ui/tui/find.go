// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// findKey opens the Search view as a find in the open list: scoped to the source the list shows
// and the kind of match the list shows.
const findKey = "f"

// openFind opens the Search view as a find in the open list, with the input in focus: albums on
// the Albums view, artists on the Artists view and tracks on the Tracks view, of the active
// source alone, and playlists on the Playlists view, of the source it lists. gofi's own
// playlists have no find, since no search reaches them, and every other view has none either.
//
// Returns:
//   - bool: whether the open view has a find, which opened.
func (m *Model) openFind() bool {
	kind, ok := findKind(m.view.tab)
	if !ok {
		return false
	}

	key := m.listedKey()
	if key == "" || key == sources.PlaylistsKey {
		return false
	}

	m.view.search.find(key, kind)
	m.openSearch()

	return true
}

// find starts a find: an empty search scoped to one source that asks it for one kind of match.
// The scope of the search before the find is kept, and comes back as the find ends. A find
// started while another holds its results keeps the scope from before the first.
//
// Parameters:
//   - scope: the Key of the source to search.
//   - kind: the kind of match to ask for.
func (s *searchState) find(scope string, kind search.Kind) {
	if s.kind == search.KindAll {
		s.before = s.scope
	}

	s.scope, s.kind, s.query = scope, kind, ""
	s.restart()
}

// endFind ends a find: the search asks for every kind again, in the scope it had before the
// find. A search that is no find stays as it is.
func (s *searchState) endFind() {
	if s.kind == search.KindAll {
		return
	}

	s.scope, s.kind, s.before = s.before, search.KindAll, ""
}

// findKind returns the kind of match a find in a view asks for: the kind the view lists.
//
// Parameters:
//   - open: the open view.
//
// Returns:
//   - search.Kind: albums for the Albums view, artists for the Artists view and tracks for the
//     Tracks view.
//   - bool: false for a view with no find.
func findKind(open tab) (search.Kind, bool) {
	switch open {
	case tabAlbums:
		return search.KindAlbums, true
	case tabArtists:
		return search.KindArtists, true
	case tabTracks:
		return search.KindTracks, true
	case tabPlaylists:
		return search.KindPlaylists, true
	case tabQueue, tabRadio, tabSources:
		return search.KindAll, false
	default:
		return search.KindAll, false
	}
}
