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

	if playlist, ok := m.view.lists.Opened(); ok && m.view.tab == panelview.TabPlaylists {
		shown.Opened, shown.Loaded = warm.Target{Source: playlist.Source, Ref: playlist.Ref}, m.view.lists.Loaded()

		for track := range m.view.lists.Tracks() {
			shown.First = warm.Target{Source: track.Source, Ref: track.Ref}

			break
		}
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
	case vw.dialog != nil, vw.welcome != nil, vw.settings != nil, vw.nowPlaying.Showing():
		return warm.Target{}
	case vw.search.Showing():
		if track, ok := vw.search.FocusedTrack(); ok {
			return warm.Target{Source: track.Source, Ref: track.Ref}
		}

		return warm.Target{}
	case vw.tab == panelview.TabPlaylists:
		row, ok := vw.lists.Focused()
		if !ok {
			return warm.Target{}
		}

		return warm.Target{Source: row.Track.Source, Ref: row.Track.Ref}
	case vw.tab == panelview.TabQueue:
		row, ok := vw.queue.Focused()
		if !ok {
			return warm.Target{}
		}

		return warm.Target{Source: row.Item.Source, Ref: row.Item.Ref}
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
