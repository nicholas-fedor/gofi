// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cover

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// FocusSearch opens the Search view with the input in focus, or moves the focus back to the input
// while the results have it.
func (c *Cover) FocusSearch() {
	if !c.search.Showing() {
		c.CloseCovers()
		c.OpenSearch()
	}

	c.search.FocusInput()
}

// LeaveSearch closes the Search view while it shows.
func (c *Cover) LeaveSearch() {
	if c.search.Showing() {
		c.search.Close()
	}
}

// OpenFind opens the Search view as a find in the open list, with the input in focus.
//
// The Albums, Artists, and Tracks views find albums, artists, and tracks of the active source
// alone, and the Playlists view playlists of the source it lists. Every other view has none, and
// neither have gofi's own playlists, since no search covers them.
//
// Returns:
//   - bool: whether the open view has a find, which opened.
func (c *Cover) OpenFind() bool {
	kind, ok := c.findKind(c.tabs.Current())
	if !ok {
		return false
	}

	key := c.listedKey()
	if key == "" || key == source.PlaylistsKey {
		return false
	}

	c.search.Find(key, kind)
	c.OpenSearch()

	return true
}

// OpenSearch shows the Search view over the open tab, with the input in focus.
func (c *Cover) OpenSearch() {
	c.search.Open()
}

// SearchMsg handles the key presses and the pastes while the Search view shows.
//
// The view receives its other messages as one of the TUI's views.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Search view's to handle.
func (c *Cover) SearchMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		return c.search.Update(msg)
	case tea.KeyPressMsg:
		if !c.search.Showing() {
			return nil, false
		}

		return c.searchKey(msg)
	default:
		return nil, false
	}
}

// searchKey handles a key press while the Search view shows.
//
// An open menu gets every key from the TUI. Otherwise ctrl+c quits from either focus, and the view
// takes the rest.
//
// Of the keys the view leaves, the favorite key marks or unmarks the artist, album, or track under
// the cursor. The add to playlist key opens the Add to playlist menu for the album or track under
// it.
//
// The tab keys close the view and open their tab. The keys that open another view close it and are
// then left to the TUI, which opens that view. The menu key and the global keys that quit and drive
// playback keep their meaning.
//
// Ctrl+r and ctrl+s refresh and pick the source of the Albums tab, so they do nothing here.
//
// Parameters:
//   - msg: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key goes no further.
func (c *Cover) searchKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	key := msg.String()

	switch {
	case c.MenuOpen():
		return nil, false
	case key == keymap.Quit:
		return tea.Quit, true
	default:
		// The view and the keys it leaves follow.
	}

	if cmd, ok := c.search.Key(key, msg.Text); ok {
		return cmd, true
	}

	if tab, ok := view.TabFor(key); ok {
		c.search.Close()

		return c.tabs.Open(tab), true
	}

	return c.leftKey(key)
}

// leftKey handles a key that the Search view and the tabs leave while the results have focus.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key goes no further, which is false for a key that opens another view.
func (c *Cover) leftKey(key string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Favorite:
		return c.favorite(), true
	case key == keymap.AddTo, key == keymap.AddToShift:
		return c.openAddTo(), true
	case leavesSearch(key):
		c.search.Close()

		return nil, false
	case passesSearch(key):
		return c.key(key), true
	default:
		return nil, true
	}
}

// findKind returns the kind of match a find in a view searches for, which is the kind the view
// lists.
//
// Parameters:
//   - open: the open view.
//
// Returns:
//   - catalog.Kind: albums for the Albums view, artists for the Artists view, tracks for the Tracks
//     view, and playlists for the Playlists view.
//   - bool: false for a view with no find.
func (c *Cover) findKind(open view.TabNumber) (catalog.Kind, bool) {
	spec := c.tabs.Spec(open)
	if !spec.Tab.Finds {
		return catalog.KindAll, false
	}

	return spec.Tab.Find, true
}

// leavesSearch reports whether a key opens another view in place of the search results. Those are
// the keys of the Now playing and Settings views, the log, and the place of what plays.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key closes the Search view.
func leavesSearch(key string) bool {
	switch key {
	case keymap.NowPlaying, keymap.ShowPlaying, keymap.Settings, keymap.Log:
		return true
	default:
		return false
	}
}

// passesSearch reports whether a key keeps its global meaning while the search results have focus.
//
// Those are the menu key and the keys that quit and drive playback. The plain arrows scope the
// search there instead of seeking, so only their shifted forms seek.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key passes to the global keys.
func passesSearch(key string) bool {
	if keymap.Quits(key) {
		return true
	}

	switch key {
	case keymap.ContextMenu, keymap.ContextMenuKey:
		return true
	case keymap.Space, keymap.Next, keymap.Prev, keymap.Shuffle, keymap.Repeat, keymap.VolumeUp, keymap.VolumeUpPlain,
		keymap.VolumeDown, keymap.Mute, keymap.JumpBack, keymap.JumpForward:
		return true
	default:
		return false
	}
}
