// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package desktop

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/doctor"
)

// CheckMsg delivers the doctor's check of the desktop.
type CheckMsg struct {
	// check is the outcome.
	check doctor.Check
}

// Update takes in the outcome of one of the section's reads, which are the desktop check and the
// terminals the Terminal picker offers.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, as nothing follows the reads.
//   - bool: whether the message was the section's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case CheckMsg:
		s.check.check, s.check.done = msg.check, true

		return nil, true
	case TerminalsMsg:
		s.terminals.preferred, s.terminals.found = msg.preferred, msg.found

		return nil, true
	default:
		return nil, false
	}
}
