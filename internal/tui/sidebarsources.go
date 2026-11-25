// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// listSources lists the sources as the lineup holds them now. The sidebar always lists them, with
// the source the open view lists marked and the counts of the kind the open view counts.
func (m *Model) listSources() {
	m.view.lineup = m.follower.SidebarChoices(m.view.cover.CountKind())
	m.view.active = slices.IndexFunc(m.view.lineup, func(entry sourcelist.Choice) bool {
		return entry.Key == m.listedKey()
	})
}

// listedKey returns the key of the source the open view lists, which the sidebar marks and the
// source menu opens on: the Playlists view's source while that view is open, or else the active
// source.
//
// Returns:
//   - string: the key, or "" while there is none.
func (m *Model) listedKey() string {
	if m.view.tabs.Current() == panelview.TabPlaylists {
		return m.view.lists.SourceKey()
	}

	src, _ := m.lineup.Active()

	return src.Key
}

// sourceTitle names a track's source as the sidebar lists it, with a server's host after it,
// such as Navidrome · music.home.lan. A source the sidebar does not list shows its kind, such as
// Internet radio for a station.
//
// Parameters:
//   - lineup: the sources as the sidebar lists them.
//   - kinds: declares the label of each kind of source.
//   - key: the key of the source, such as "subsonic:3".
//
// Returns:
//   - string: the source's display name, and its host when it has one.
func sourceTitle(lineup []sourcelist.Choice, kinds accounts.Declarer, key string) string {
	for i := range lineup {
		if lineup[i].Key == key {
			return format.Join(lineup[i].Name, lineup[i].Host)
		}
	}

	return accounts.SourceLabel(key, kinds)
}

// openAddMenu opens the add source menu over the Sources view, with the cursor on its first kind.
// The Sources view opens first when another view shows, as its key opens it. The main panel takes
// the focus, as it does for every menu. The compact and full layouts alone draw it.
//
// Returns:
//   - tea.Cmd: the command the Sources view starts as it opens, or nil.
func (m *Model) openAddMenu() tea.Cmd {
	if !layout.Browses(layout.For(m.width, m.height)) {
		return nil
	}

	cmd := m.goTo(panelview.TabSources)

	m.view.closeMenus()

	m.view.focus = focusMain
	m.view.sources.OpenMenu()

	return cmd
}
