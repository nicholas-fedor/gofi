// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// listSources lists the sources as the lineup holds them now. The sidebar always lists them, with
// the source the open view lists marked and the counts of the kind the open view counts.
func (m *Model) listSources() {
	m.view.lineup = m.lineup.SidebarChoices(m.view.countKind())
	m.view.active = slices.IndexFunc(m.view.lineup, func(entry tuiview.Choice) bool {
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
	if m.view.tab == tabPlaylists {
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
//   - key: the key of the source, such as "subsonic:3".
//
// Returns:
//   - string: the source's display name, and its host when it has one.
func sourceTitle(lineup []tuiview.Choice, key string) string {
	for i := range lineup {
		if lineup[i].Key == key {
			return format.Join(lineup[i].Name, lineup[i].Host)
		}
	}

	return accounts.SourceLabel(key)
}
