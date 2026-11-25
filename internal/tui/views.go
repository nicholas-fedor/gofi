// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// helpMsg handles the key presses of the help overlay: every key but ctrl+c while it shows, and the
// help key that opens it. The help key opens it over the compact and full layouts. It does not
// while the source or sort menu or the remove dialog of the Sources view is open. Nor does it while
// the search input has focus, where the key types a question mark.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the overlay took the message, which starts no command.
func (m *Model) helpMsg(msg tea.Msg) bool {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return false
	}

	key := press.String()
	if !m.view.help.Open && (key != keymap.Help || !m.helpAllowed()) {
		return false
	}

	return m.view.help.Key(key)
}

// helpAllowed reports whether the help key opens the help overlay.
//
// Returns:
//   - bool: whether the layout browses and neither a menu, the remove dialog, the search input
//     nor a settings field takes the key.
func (m *Model) helpAllowed() bool {
	vw := &m.view

	return layout.Browses(layout.For(m.width, m.height)) && !vw.cover.MenuOpen() &&
		!vw.cover.Search().Typing() && vw.typingPart(layout.For(m.width, m.height)) == nil
}

// press handles a key press outside the Search view. The keys of panel focus come first, then
// what covers the open tab of the compact and full layouts: the toasts, and the Now playing and
// Settings views. While one of
// those views shows, the keys it leaves are the global keys, which skip the tab it hides.
// Otherwise the open view takes the key when it binds keys the global keys also use, and the rest
// go to key.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) press(key string) tea.Cmd {
	if cmd, ok := m.focusKey(key); ok {
		return cmd
	}

	if cmd, ok := m.view.cover.CoverKey(key, m.width, m.height); ok {
		return cmd
	}

	// The open source or sort menu and the mini layout take the key instead of the open view.
	if m.view.cover.TabHidden() || m.view.cover.MenuOpen() || !layout.Browses(layout.For(m.width, m.height)) {
		return m.key(key)
	}

	// The open view takes the keys it binds that the global keys also use, such as the arrows
	// that move between the Artists view's columns rather than seek, and n that adds a source on
	// the Sources view.
	if cmd, ok := m.view.tabs.Key(key); ok {
		return cmd
	}

	return m.key(key)
}

// sourcesChanged takes in a change the Sources view made to the source list. The search asks the
// new list from its next query. When the active source was removed, the album detail of one of its
// albums closes and its artist filters nothing more. The source that took its place is listed with
// every album.
//
// Parameters:
//   - msg: the change.
//
// Returns:
//   - tea.Cmd: the commands for the new active source's first pages, or nil.
func (m *Model) sourcesChanged(msg panelview.SourcesChangedMsg) tea.Cmd {
	if !msg.Switched {
		return nil
	}

	return m.relist(panelview.Switched)
}

// pickSource lists a source of the sidebar, as a click on its row does. A source that keeps
// playlists alone, such as YouTube, opens the Playlists view on it, and so does any source that
// keeps playlists while that view shows. Any other source becomes the active source, and the
// Albums tab opens on it in place of the Playlists view.
//
// Parameters:
//   - index: the source's place in the sidebar.
//
// Returns:
//   - tea.Cmd: the commands for the source's first pages, or nil.
func (m *Model) pickSource(index int) tea.Cmd {
	all := m.follower.All()
	if index < 0 || index >= len(all) {
		return nil
	}

	src := &all[index]
	shown := m.view.tabs.Current() == panelview.TabPlaylists && !m.view.cover.TabHidden()

	switch {
	case src.Lists != nil && (src.PlaylistsOnly || shown):
		return tea.Batch(m.goTo(panelview.TabPlaylists), m.view.lists.Choose(src.Key))
	case shown:
		return tea.Batch(m.goTo(panelview.TabAlbums), m.switchSource(func() bool { return m.lineup.Choose(src.Key) }))
	default:
		return m.switchSource(func() bool { return m.lineup.Choose(src.Key) })
	}
}

// goTo opens a view of the compact and full layouts from wherever the main panel shows, as the
// view's number key does. Before the view opens, the search stops. The Now playing and Settings
// views close, and a theme preview is put back.
//
// Parameters:
//   - next: the view to open.
//
// Returns:
//   - tea.Cmd: the command the view starts as it opens, or nil.
func (m *Model) goTo(next panelview.TabNumber) tea.Cmd {
	m.view.cover.LeaveSearch()
	m.view.cover.CloseCovers()

	return m.view.tabs.Open(next)
}
