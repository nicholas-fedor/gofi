// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package code

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// TickMsg moves the countdown of a code on by a second.
type TickMsg struct {
	// Owner is the dialog whose countdown it is.
	Owner any
	// Gen is the wait's number.
	Gen uint64
}

// tickEvery is how often a code's countdown moves on.
const tickEvery = time.Second

// A tick identifies the dialog whose countdown it is.
var _ dialog.Outcome = (*TickMsg)(nil)

// Call returns the dialog whose countdown ticks, and the wait's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the wait's number.
func (m TickMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// NextTick waits a second before the countdown moves on.
//
// Parameters:
//   - owner: the dialog whose countdown it is.
//   - gen: the wait's number.
//
// Returns:
//   - tea.Cmd: the tick, which delivers a [TickMsg].
func NextTick(owner any, gen uint64) tea.Cmd {
	return tea.Tick(tickEvery, func(time.Time) tea.Msg { return TickMsg{Owner: owner, Gen: gen} })
}
