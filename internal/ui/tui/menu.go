// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/roster"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// sourceMenu is the state of the source menu, which hangs under the source picker of the open
// view's panel and lists the sources that view can list, with their status and count.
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
	// count is what the entry shows the source lists: in the sidebar, how many of the kind the
	// open view counts, and in the source menu, how many albums, or playlists in the Playlists
	// view's menu. It is 0 while it is not known.
	count int
	// status is what the menu says about the source.
	status accounts.Status
	// counted reports whether count is known.
	counted bool
}

// openMenu opens the source menu over the open view, with the cursor on the source it lists.
func (m *Model) openMenu() {
	entries := m.menuSources()
	key := m.listedKey()

	cursor := max(slices.IndexFunc(entries, func(entry menuEntry) bool { return entry.key == key }), 0)

	m.view.menu = sourceMenu{entries: entries, cursor: cursor, open: true}
}

// listSources lists the sources as the source set holds them now: in the sidebar always, with
// the source the open view lists marked and the counts of the kind the open view counts, and in
// the source menu while it is open.
func (m *Model) listSources() {
	m.view.lineup = menuEntries(m.lineup, m.view.countKind())
	m.view.active = slices.IndexFunc(m.view.lineup, func(entry menuEntry) bool { return entry.key == m.listedKey() })

	if m.view.menu.open {
		m.view.menu.entries = m.menuSources()
	}
}

// listedKey returns the key of the source the open view lists, which the sidebar marks and the
// source menu opens on: the Playlists view's source while that view is open, or else the active
// source.
//
// Returns:
//   - string: the key, or "" while there is none.
func (m *Model) listedKey() string {
	if m.view.tab == tabPlaylists {
		return m.view.lists.SourceKey()
	}

	src, _ := m.lineup.active()

	return src.Key
}

// menuSources lists the sources the source menu offers on the open view: the sources the
// Playlists view lists while it is open, and otherwise the sources that list albums, artists and
// tracks.
//
// Returns:
//   - []menuEntry: one entry per source, in the menu's order.
func (m *Model) menuSources() []menuEntry {
	if m.view.tab == tabPlaylists {
		return playlistEntries(m.lineup)
	}

	return libraryEntries(m.lineup)
}

// menuPress handles a key press while the source menu is open. The movement keys move the cursor,
// enter makes the source under it the one the open view lists, and esc or keymap.SourceMenu closes
// the menu. keymap.SortMenu opens the sort menu in its place where the open view has a sort picker.
// The quit keys still quit, and every other key does nothing until the menu closes.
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
	case keymap.Close, keymap.QuitGofi, keymap.QuitGofiShift, keymap.Quit:
		return tea.Quit
	case "up", "k", "down", "j":
		menu.cursor = paging.Moved(menu.cursor, len(menu.entries), 0, key)
	case keymap.Enter:
		menu.open = false

		if menu.cursor >= len(menu.entries) {
			return nil
		}

		return m.chooseListed(menu.entries[menu.cursor].key)
	case "esc", keymap.SourceMenu:
		menu.open = false
	case keymap.SortMenu:
		if m.sortAllowed() {
			m.openSort()
		}
	default:
		// Other keys wait for the menu to close.
	}

	return nil
}

// chooseListed makes the source with key the one the open view lists: the Playlists view's
// source while that view is open, or else the active source.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - tea.Cmd: the commands for the source's first pages, or nil when nothing changed.
func (m *Model) chooseListed(key string) tea.Cmd {
	if m.view.tab == tabPlaylists {
		return m.view.lists.Choose(key)
	}

	return m.switchSource(func() bool { return m.lineup.choose(key) })
}

// menuEntries lists every source of a set as the sidebar shows them, each with its count of the
// kind the open view counts, as sidebarCount gives it.
//
// Parameters:
//   - set: the sources.
//   - kind: what the open view counts.
//
// Returns:
//   - []menuEntry: one entry per source, in display order.
func menuEntries(set *sourceSet, kind countKind) []menuEntry {
	all := set.all()
	entries := make([]menuEntry, 0, len(all))

	for i := range all {
		count, counted := set.sidebarCount(&all[i], kind)

		entries = append(entries, menuEntryOf(&all[i], func(string) (int, bool) { return count, counted }))
	}

	return entries
}

// libraryEntries lists the sources the source menu of the Albums, Artists and Tracks views
// offers: every source that lists albums, artists and tracks, which leaves out the sources that
// keep playlists alone, by their [roster.Source.PlaylistsOnly] flag, each counting its albums.
//
// Parameters:
//   - set: the sources.
//
// Returns:
//   - []menuEntry: one entry per source, in display order.
func libraryEntries(set *sourceSet) []menuEntry {
	all := set.all()
	entries := make([]menuEntry, 0, len(all))

	for i := range all {
		if !all[i].PlaylistsOnly {
			entries = append(entries, menuEntryOf(&all[i], set.total))
		}
	}

	return entries
}

// playlistEntries lists the sources the Playlists view's source menu offers, in its order, each
// counting its playlists.
//
// Parameters:
//   - set: the sources.
//
// Returns:
//   - []menuEntry: one entry per source.
func playlistEntries(set *sourceSet) []menuEntry {
	listed := set.playlistSources()
	entries := make([]menuEntry, 0, len(listed))

	for i := range listed {
		entries = append(entries, menuEntryOf(&listed[i], set.playlistTotal))
	}

	return entries
}

// menuEntryOf returns how the sidebar and the source menu list a source.
//
// Parameters:
//   - src: the source.
//   - total: reads the count the entry shows, by the source's key.
//
// Returns:
//   - menuEntry: the entry.
func menuEntryOf(src *roster.Source, total func(key string) (int, bool)) menuEntry {
	count, counted := total(src.Key)

	return menuEntry{
		key: src.Key, name: src.Name, host: src.Host, count: count, status: src.Status, counted: counted,
	}
}
