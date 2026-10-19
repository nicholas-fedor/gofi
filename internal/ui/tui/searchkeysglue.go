// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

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

	m.view.search.Find(key, kind)
	m.openSearch()

	return true
}

// searchKey handles a key press while the Search view shows. Ctrl+c quits from either focus, and
// the Add to playlist menu takes every key while it is open. The view takes the rest, and of the
// keys it leaves, the favorite key marks or unmarks the artist, album or track under the cursor,
// the add to playlist key opens the Add to playlist menu for the album or track under it, the tab
// keys close the view and open their tab, and the global keys that quit and drive playback keep
// their meaning. Ctrl+r and ctrl+s refresh and pick the source of the Albums tab, so they do
// nothing here.
//
// Parameters:
//   - msg: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) searchKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()

	switch {
	case m.view.addTo.Showing():
		return m.view.addTo.Key(key)
	case key == keymap.Quit:
		return tea.Quit
	default:
		// The view and the keys it leaves follow.
	}

	if cmd, ok := m.view.search.Key(key, msg.Text); ok {
		return cmd
	}

	switch {
	case key == keymap.Favorite:
		return m.toggleFavorite()
	case key == keymap.AddTo, key == keymap.AddToShift:
		return m.openAddTo()
	case isTabKey(key):
		return tea.Batch(m.closeSearch(), m.browse(key))
	case passesSearch(key):
		return m.key(key)
	default:
		return nil
	}
}

// findKind returns the kind of match a find in a view asks for: the kind the view lists.
//
// Parameters:
//   - open: the open view.
//
// Returns:
//   - search.Kind: albums for the Albums view, artists for the Artists view, tracks for the
//     Tracks view and playlists for the Playlists view.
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

// isTabKey reports whether a key opens a tab.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether key is the number of a tab.
func isTabKey(key string) bool {
	return slices.ContainsFunc(tabs(), func(each tab) bool { return each.key() == key })
}

// passesSearch reports whether a key keeps its global meaning while the search results have
// focus: the close and quit keys and the playback keys. The plain arrows scope the search there
// instead of seeking, so only their shifted forms seek.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key passes to the global keys.
func passesSearch(key string) bool {
	switch key {
	case keymap.Close, keymap.QuitGofi, keymap.QuitGofiShift:
		return true
	case "space", "n", "p", "s", "r", "+", "=", "-", "m", "shift+left", "shift+right":
		return true
	default:
		return false
	}
}
