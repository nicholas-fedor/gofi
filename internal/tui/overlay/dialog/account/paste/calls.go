// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paste

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// PastedMsg delivers the outcome of trading the address the browser ended on for the sign-in's
// approval.
type PastedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Gen is the paste's number.
	Gen uint64
}

// A paste identifies the dialog that asked.
var _ dialog.Outcome = (*PastedMsg)(nil)

// Call returns the dialog that asked for a paste, and the paste's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the paste's number.
func (m PastedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Trade trades the pasted address for the sign-in's approval, and puts in the status line that it
// connects.
//
// It trades nothing while a paste is in flight or before the sign-in started. Nor does it trade an
// empty field, for which the status line reads "Paste the address your browser opened".
//
// Parameters:
//   - flow: the sign-in, or nil while it starts.
//   - line: the dialog's status line.
//   - run: turns work into a command that runs outside the update loop.
//   - owner: the dialog that asks, which alone takes the outcome.
//
// Returns:
//   - tea.Cmd: the paste, which delivers a [PastedMsg], or nil.
func (s *State) Trade(
	flow signin.Flow, line *form.Status, run func(fn func(ctx context.Context) tea.Msg) tea.Cmd, owner any,
) tea.Cmd {
	switch {
	case s.busy, flow == nil, s.prompt.Paste == nil:
		return nil
	case s.address.Empty():
		*line = form.Status{Text: pasteMissingCopy, Tone: form.ToneFailed}

		return nil
	default:
	}

	s.busy, s.gen = true, s.gen+1
	*line = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	paste, address, gen := s.prompt.Paste, s.address.Text(), s.gen

	return run(func(ctx context.Context) tea.Msg {
		return PastedMsg{Err: paste(ctx, address), Owner: owner, Gen: gen}
	})
}
