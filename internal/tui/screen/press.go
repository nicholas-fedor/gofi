// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/frame"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// Key handles a global or playback key press and returns the command it starts, if any.
//
// The main panel hands it the keys its views leave, and the mouse the keys of the player's
// controls. The open source or sort menu takes every key press. Otherwise ctrl+r refreshes the
// active source from any tab, or the Playlists view's source while that view shows, as the
// keymap's global keys do. The player's transport keys come next. The open list takes the rest.
// Where no list shows, the favorite key marks what plays, and the Mini player's queue takes the
// rest.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) Key(key string) tea.Cmd {
	if cmd, ok := m.panel.MenuKey(key); ok {
		return cmd
	}

	switch key {
	case keymap.Close, keymap.QuitGofi, keymap.QuitGofiShift, keymap.Quit:
		return tea.Quit
	case keymap.Refresh:
		return m.panel.RefreshSource()
	case keymap.ContextMenu, keymap.ContextMenuKey:
		return m.mouse.OpenMenu(m.menuTarget())
	default:
		if cmd, ok := m.keys.Key(key, m.state); ok {
			return cmd
		}
	}

	if layout.Browses(layout.For(m.width, m.height)) {
		return m.panel.Browse(key, m.state)
	}

	if key == keymap.Favorite {
		return m.panel.FavoritePlaying(m.state)
	}

	return m.upNext.MiniKey(key, m.state)
}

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
	if !m.help.Open && (key != keymap.Help || !m.panel.HelpAllowed(m.width, m.height)) {
		return false
	}

	return m.help.Key(key)
}

// press handles a key press outside the Search view. The keys of panel focus come first, then
// what covers the open tab of the compact and full layouts: the toasts, and the Now playing and
// Settings views. While one of those views shows, the keys it leaves are the global keys, which
// skip the tab it hides. Otherwise the open view takes the key when it binds keys the global keys
// also use, and the rest go to [Model.Key].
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

	covers := m.panel.Cover()

	if cmd, ok := covers.CoverKey(key, m.width, m.height); ok {
		return cmd
	}

	// The open source or sort menu and the mini layout take the key instead of the open view.
	if covers.TabHidden() || covers.MenuOpen() || !layout.Browses(layout.For(m.width, m.height)) {
		return m.Key(key)
	}

	// The open view takes the keys it binds that the global keys also use, such as the arrows
	// that move between the Artists view's columns rather than seek, and n that adds a source on
	// the Sources view.
	if cmd, ok := m.panel.Tabs().Key(key); ok {
		return cmd
	}

	return m.Key(key)
}

// menuTarget returns what the menu key opens a context menu on: the entry under the Up next
// panel's cursor while that panel has focus, or else the zone under the cursor of the view the
// main panel shows.
//
// Returns:
//   - func(tag any) bool: reports whether a zone's tag is the target, or nil for no target, where
//     the key opens the view's own menu.
func (m *Model) menuTarget() func(tag any) bool {
	if m.regions.Focus() == frame.FocusUpNext {
		id, ok := m.upNext.CursorEntry(m.state)
		if !ok {
			return nil
		}

		return func(tag any) bool {
			zone, ok := tag.(upnext.PanelZone)

			return ok && zone.ID == id
		}
	}

	part := m.panel.Cover().ShownPart()
	if part == nil {
		return nil
	}

	want := part.CursorZone()
	if want == nil {
		return nil
	}

	return func(tag any) bool { return tag == want }
}
