// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package choose

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// ApprovedMsg delivers the options to choose from once the user approved the code.
type ApprovedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Choose offers the options to choose from.
	Choose signin.Choose
	// Gen is the call's number.
	Gen uint64
}

// An approval identifies the dialog that asked.
var _ dialog.Outcome = (*ApprovedMsg)(nil)

// Call returns the dialog that asked for a wait for an approval, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m ApprovedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Wait waits for the approval of a code whose approval offers options to choose from.
//
// A wait that runs out fails as an expired code.
//
// Parameters:
//   - ctx: the wait's context, which the dialog cancels.
//   - flow: the sign-in, past its code.
//   - owner: the dialog that asks, which alone takes the outcome.
//   - gen: the call's number.
//
// Returns:
//   - tea.Cmd: the wait, which delivers an [ApprovedMsg].
func Wait(ctx context.Context, flow signin.Flow, owner any, gen uint64) tea.Cmd {
	return func() tea.Msg {
		step, err := flow.Next(ctx)
		choose, ok := step.(signin.Choose)

		if err == nil && !ok {
			err = signin.ErrNeedsUser
		}

		return ApprovedMsg{Err: signin.Expired(ctx, err), Owner: owner, Choose: choose, Gen: gen}
	}
}
