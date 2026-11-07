// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	tea "charm.land/bubbletea/v2"
)

// dismissedMsg delivers the outcome of recording the first run dismissed.
type dismissedMsg struct {
	// err is the failure, or nil.
	err error
}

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

// Land takes in the outcome of a count, or the pause before one. Neither closes the dialog.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - cmd: the count the pause starts, or nil.
//   - closed: always false.
//   - ok: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	switch msg := msg.(type) {
	case tickMsg:
		if msg.gen != d.gen {
			return nil, false, true
		}

		return d.Count(), false, true
	case countedMsg:
		d.landCount(&msg)

		return nil, false, true
	default:
		return nil, false, false
	}
}
