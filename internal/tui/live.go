// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/themes"
)

// liveMsg handles what changes while the TUI runs without the TUI asking for it:
//   - the settings after a change.
//   - the themes directory read again for a theme the TUI did not know.
//   - the radio stations after a gofi radio command changed them.
//   - gofi's own playlists after a gofi playlist command changed them.
//   - the favorites and the plays after a command or a play changed them.
//   - the scans and the watch of the music folders.
//   - a source a gofi source command put in search or took out, which the Sources view shows.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the change starts, or nil.
//   - bool: whether the message was one of them.
func (m *Model) liveMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case ask.LocalSearchMsg:
		m.followLocalSearch(&msg)

		return nil, true
	case live.SettingsMsg:
		read := m.themes.SettingsChanged(msg.Pick)

		// The Sources view, while it is the open tab, reads its details again, since they show
		// the music folders.
		if m.view.panel.Tabs().Current() == panelview.TabSources {
			return tea.Batch(read, m.view.panel.SourcesView().Open()), true
		}

		return read, true
	case live.QuitsMsg:
		m.quit.SetQuits(msg.Quits)

		return nil, true
	case ask.ListedMsg:
		return m.view.panel.TakeListing(&msg), true
	case live.SearchMsg:
		found := panelview.SourceSearchMsg{Err: nil, Key: msg.Key, On: msg.On}

		return m.view.panel.Tabs().Msg(panelview.TabSources, found), true
	case themes.ReadMsg:
		m.themes.LandThemes(&msg)

		return nil, true
	default:
		return nil, m.landLibrary(msg)
	}
}

// followLocalSearch puts the music folders in search or leaves them out as search.local says after
// a change of the settings. The search asks the new members from its next query, as after the
// Sources view's i, and the Local card shows the change. A lineup that has the music folders that
// way already stays as it is. That happens after i or gofi source search local, which also deliver
// the change.
//
// Parameters:
//   - msg: whether a search of every source asks the music folders.
func (m *Model) followLocalSearch(msg *ask.LocalSearchMsg) {
	src, ok := m.follower.ByKey(source.LocalKey)
	if !ok || src.InSearch == msg.On {
		return
	}

	m.follower.MarkInSearch(source.LocalKey, msg.On)
}
