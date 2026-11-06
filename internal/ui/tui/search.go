// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
)

// openSearch shows the Search view over the open tab, with the input in focus.
func (m *Model) openSearch() {
	m.view.search.Open()
}

// closeSearch stops the search and goes back to the tab the Search view showed over.
//
// Returns:
//   - tea.Cmd: the commands for the albums that tab may now show, or nil.
func (m *Model) closeSearch() tea.Cmd {
	m.view.search.Close()

	return m.view.albums.Load()
}

// openFind opens the Search view as a find in the open list, with the input in focus. The Albums,
// Artists and Tracks views find albums, artists and tracks of the active source alone. The
// Playlists view finds playlists of the source it lists. gofi's own playlists have no find, since
// no search reaches them. Every other view has none either.
//
// Returns:
//   - bool: whether the open view has a find, which opened.
func (m *Model) openFind() bool {
	kind, ok := m.view.findKind(m.view.tab)
	if !ok {
		return false
	}

	key := m.listedKey()
	if key == "" || key == source.PlaylistsKey {
		return false
	}

	m.view.search.Find(key, kind)
	m.openSearch()

	return true
}

// searchMsg handles the key presses and the pastes while the Search view shows, and its ask to
// go back to the tab it showed over, whose albums then load. Its other messages reach it as a
// part.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Search view's to handle.
func (m *Model) searchMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case searchview.ClosedMsg:
		return m.view.albums.Load(), true
	case tea.PasteMsg:
		return m.view.search.Update(msg)
	case tea.KeyPressMsg:
		if !m.view.search.Showing() {
			return nil, false
		}

		return m.searchKey(msg), true
	default:
		return nil, false
	}
}

// searchKey handles a key press while the Search view shows. Ctrl+c quits from either focus, and
// the Add to playlist menu takes every key while it is open. The view takes the rest. Of the keys
// the view leaves, the favorite key marks or unmarks the artist, album or track under the cursor.
// The add to playlist key opens the Add to playlist menu for the album or track under it. The tab
// keys close the view and open their tab. The global keys that quit and drive playback keep their
// meaning. Ctrl+r and ctrl+s refresh and pick the source of the Albums tab, so they do nothing
// here.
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
//   - media.Kind: albums for the Albums view, artists for the Artists view, tracks for the
//     Tracks view and playlists for the Playlists view.
//   - bool: false for a view with no find.
func (vw *view) findKind(open tab) (media.Kind, bool) {
	spec := vw.spec(open)
	if !spec.finds {
		return media.KindAll, false
	}

	return spec.find, true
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
	case keymap.Space, keymap.Next, keymap.Prev, keymap.Shuffle, keymap.Repeat, keymap.VolumeUp, keymap.VolumeUpPlain,
		keymap.VolumeDown, keymap.Mute, keymap.JumpBack, keymap.JumpForward:
		return true
	default:
		return false
	}
}
