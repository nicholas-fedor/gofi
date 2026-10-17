// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	tea "charm.land/bubbletea/v2"
)

// tickMsg ends the pause after a folder changed, when the count starts unless the folders
// changed again.
type tickMsg struct {
	// gen is the count's number.
	gen uint64
}

// countedMsg delivers the outcome of a count.
type countedMsg struct {
	// err is the failure, such as the count being stopped, or nil.
	err error
	// files is how many audio files the folders hold.
	files int
	// gen is the count's number.
	gen uint64
	// missing reports whether no folder could be opened.
	missing bool
}

// Land takes in the outcome of a count, or the pause before one.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the count the pause starts, or nil.
//   - bool: whether the message was the dialog's.
func (d *Dialog) Land(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tickMsg:
		if msg.gen != d.gen {
			return nil, true
		}

		return d.Count(), true
	case countedMsg:
		d.landCount(&msg)

		return nil, true
	default:
		return nil, false
	}
}
