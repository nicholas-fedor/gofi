// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
)

// listSources lists the sources as the lineup holds them now. The sidebar always lists them, with
// the source the open view lists marked and the counts of the kind the open view counts.
func (m *Model) listSources() {
	m.view.lineup = m.follower.SidebarChoices(m.view.panel.Cover().CountKind())
	m.view.active = slices.IndexFunc(m.view.lineup, func(entry sourcelist.Choice) bool {
		return entry.Key == m.view.panel.ListedKey()
	})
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
