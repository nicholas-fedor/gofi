// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"
)

// sourceMenu is the state of the source menu, which hangs under the source picker of the Albums
// panel and lists every source with its status and count.
type sourceMenu struct {
	// entries are the sources the menu lists, in display order. The model lists them again after
	// every message while the menu is open, so statuses and counts change as calls come back.
	entries []menuEntry
	// cursor is the position of the highlighted entry.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
}

// menuEntry is one source as the source menu and the sidebar list it.
type menuEntry struct {
	// key is the key of the source, such as "local" or "navidrome:3".
	key string
	// name is the display name of the source.
	name string
	// host is the host name of a server, such as music.home.lan, or "" for the local files.
	host string
	// count is how many albums the source lists, or 0 while it is not known.
	count int
	// status is what the menu says about the source.
	status Status
	// counted reports whether count is known.
	counted bool
}

// sourceMenuKey opens and closes the source menu, as the keymap and help overlay boards bind it.
// It pairs with ctrl+r, which refreshes the source.
const sourceMenuKey = "ctrl+s"

// openMenu opens the source menu with the cursor on the active source.
func (m *Model) openMenu() {
	m.view.menu = sourceMenu{entries: menuEntries(m.lineup), cursor: m.lineup.position(), open: true}
}

// listSources lists the sources as the source set holds them now: in the sidebar always, with
// the active one marked, and in the source menu while it is open.
func (m *Model) listSources() {
	m.view.lineup = menuEntries(m.lineup)
	m.view.active = m.lineup.position()

	if m.view.menu.open {
		m.view.menu.entries = m.view.lineup
	}
}

// menuPress handles a key press while the source menu is open. The movement keys move the
// cursor, enter makes the source under it active, and esc or sourceMenuKey closes the menu.
// sortMenuKey opens the sort menu in its place where the open view has a sort picker. The quit
// keys still quit, and every other key does nothing until the menu closes.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of a newly chosen source, tea.Quit for a quit
//     key, or nil.
func (m *Model) menuPress(key string) tea.Cmd {
	menu := &m.view.menu

	switch key {
	case "q", "ctrl+c":
		return tea.Quit
	case "up", "k", "down", "j":
		menu.cursor = moved(menu.cursor, len(menu.entries), 0, key)
	case enterKey:
		menu.open = false

		chosen := menu.cursor

		return m.switchSource(func() bool { return m.lineup.choose(chosen) })
	case "esc", sourceMenuKey:
		menu.open = false
	case sortMenuKey:
		if m.sortAllowed() {
			m.openSort()
		}
	default:
		// Other keys wait for the menu to close.
	}

	return nil
}

// menuEntries lists the sources of a set as the source menu shows them.
//
// Parameters:
//   - set: the sources.
//
// Returns:
//   - []menuEntry: one entry per source, in display order.
func menuEntries(set *sourceSet) []menuEntry {
	all := set.all()
	entries := make([]menuEntry, 0, len(all))

	for i := range all {
		count, counted := set.total(all[i].Key)

		entries = append(entries, menuEntry{
			key: all[i].Key, name: all[i].Name, host: all[i].Host, count: count, status: all[i].Status,
			counted: counted,
		})
	}

	return entries
}
