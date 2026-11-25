// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// followWarm keeps the warms in step with what the frame shows, after every message: the item
// under the cursor of the view that shows, and the playlist whose detail the Playlists view shows
// with its first entry.
//
// Returns:
//   - tea.Cmd: the warm of the first entry, the dwell, both, or nil.
func (m *Model) followWarm() tea.Cmd {
	shown := warm.Shown{Row: m.cursorItem(), Opened: warm.Target{}, First: warm.Target{}, Loaded: false}

	if m.view.tabs.Current() == panelview.TabPlaylists {
		lists := m.view.lists.Warms()

		shown.Opened, shown.First, shown.Loaded = lists.Opened, lists.First, lists.Loaded
	}

	return warmCmd(m.view.warm.Follow(&shown, m.view.now()))
}

// landWarm takes in the end of a dwell and the end of a warm.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the warm a dwell starts, the rest of its wait, or nil.
//   - bool: whether the message was the warms'.
func (m *Model) landWarm(msg tea.Msg) (tea.Cmd, bool) {
	landed, ok := msg.(warm.Landed)
	if !ok {
		return nil, false
	}

	return warmCmd(m.view.warm.Land(landed, m.view.now())), true
}

// cursorItem returns the item under the cursor of the view that shows: a track of the search,
// a row of the Playlists view's detail, or an entry of the Queue view. A dialog, the first run, the
// Settings view and the Now playing view show none.
//
// Returns:
//   - warm.Target: the item, or the zero target when the view shows none.
func (m *Model) cursorItem() warm.Target {
	vw := &m.view

	switch {
	case vw.dialogs.Covers(), vw.cover.Settings() != nil, vw.cover.NowPlaying().Showing():
		return warm.Target{}
	case vw.cover.Search().Showing():
		return vw.cover.Search().Warms().Row
	case vw.tabs.Current() == panelview.TabPlaylists:
		return vw.lists.Warms().Row
	case vw.tabs.Current() == panelview.TabQueue:
		return vw.queue.Warms().Row
	default:
		return warm.Target{}
	}
}

// warmCmd runs each of the warms' steps as a command outside the update loop, which delivers
// what the step lands.
//
// Parameters:
//   - steps: the steps.
//
// Returns:
//   - tea.Cmd: the steps' commands, or nil for none.
func warmCmd(steps []warm.Step) tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(steps))

	for _, step := range steps {
		cmds = append(cmds, func() tea.Msg { return step() })
	}

	return tea.Batch(cmds...)
}
