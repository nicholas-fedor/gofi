// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// FollowWarm updates the warms to what the frame shows, after every message. That is the item under
// the cursor of the view that shows, and the playlist whose detail the Playlists view shows with
// its first entry.
//
// Parameters:
//   - covered: whether a dialog or the first run covers the main panel, which then shows no item.
//
// Returns:
//   - tea.Cmd: the warm of the first entry, the dwell, both, or nil.
func (p *Panel) FollowWarm(covered bool) tea.Cmd {
	shown := warm.Shown{Row: p.warmShown(covered), Opened: warm.Target{}, First: warm.Target{}, Loaded: false}

	if p.tabs.Current() == view.TabPlaylists {
		lists := p.lists.Warms()

		shown.Opened, shown.First, shown.Loaded = lists.Opened, lists.First, lists.Loaded
	}

	return warmCmd(p.warm.Follow(&shown, p.now()))
}

// LandWarm takes in the end of a dwell and the end of a warm.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the warm a dwell starts, the rest of its wait, or nil.
//   - bool: whether the message was the warms'.
func (p *Panel) LandWarm(msg tea.Msg) (tea.Cmd, bool) {
	landed, ok := msg.(warm.Landed)
	if !ok {
		return nil, false
	}

	return warmCmd(p.warm.Land(landed, p.now())), true
}

// warmShown returns the item under the cursor of the view that shows. The item is a track of the
// search, a row of the Playlists view's detail, or an entry of the Queue view.
//
// A dialog, the first run, the Settings view, and the Now playing view show none.
//
// Parameters:
//   - covered: whether a dialog or the first run covers the main panel.
//
// Returns:
//   - warm.Target: the item, or the zero target when the view shows none.
func (p *Panel) warmShown(covered bool) warm.Target {
	switch {
	case covered, p.cover.Settings() != nil, p.cover.NowPlaying().Showing():
		return warm.Target{}
	case p.cover.Search().Showing():
		return p.cover.Search().Warms().Row
	case p.tabs.Current() == view.TabPlaylists:
		return p.lists.Warms().Row
	case p.tabs.Current() == view.TabQueue:
		return p.queue.Warms().Row
	default:
		return warm.Target{}
	}
}

// warmCmd runs each of the warms' steps as a command outside the update loop, which delivers the
// message the step returns.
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
