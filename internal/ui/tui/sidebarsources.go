// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// listSources lists the sources as the lineup holds them now. The sidebar always lists them, with
// the source the open view lists marked and the counts of the kind the open view counts.
func (m *Model) listSources() {
	m.view.lineup = sidebarChoices(m.lineup, m.view.countKind())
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

	src, _ := m.lineup.active()

	return src.Key
}

// sidebarChoices lists every source of a set as the sidebar shows them, each with its count of the
// kind the open view counts as the sidebar shows it. A source that keeps playlists alone counts
// nothing but its playlists.
//
// Parameters:
//   - set: the sources.
//   - kind: what the open view counts.
//
// Returns:
//   - []tuiview.Choice: one entry per source, in display order.
func sidebarChoices(set *lineup, kind countKind) []tuiview.Choice {
	all := set.all()
	entries := make([]tuiview.Choice, 0, len(all))

	for i := range all {
		count, counted := set.sidebarCount(&all[i], kind)

		entries = append(entries, choiceOf(&all[i], func(string) (int, bool) { return count, counted }))
	}

	return entries
}

// choiceOf returns how the sidebar and the source menu list a source.
//
// Parameters:
//   - src: the source.
//   - total: reads the count the entry shows, by the source's key.
//
// Returns:
//   - tuiview.Choice: the entry.
func choiceOf(src *source.Connection, total func(key string) (int, bool)) tuiview.Choice {
	count, counted := total(src.Key)

	return tuiview.Choice{
		Key: src.Key, Name: src.Name, Host: src.Host, Count: count, Status: src.Status, Counted: counted,
	}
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
