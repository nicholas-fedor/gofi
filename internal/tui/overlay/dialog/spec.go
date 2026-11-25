// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Spec is how the TUI opens a dialog package's dialogs and takes in their outcomes.
//
// Each dialog package owns the specs of its dialogs, and the TUI lists them.
type Spec struct {
	// Open opens the dialog a view's ask names, over the runtime. It reports false for a message
	// that is no ask of it, and may answer an ask with no dialog, such as one for a library gofi
	// does not keep here.
	Open func(rt *Runtime, msg tea.Msg) (Dialog, tea.Cmd, bool)
	// Land takes in an outcome of the dialogs, whether the dialog still shows or not, such as a
	// station added, or is nil for dialogs whose outcomes the dialog alone takes. It reports false
	// for a message that is no outcome of them.
	Land func(rt *Runtime, msg tea.Msg) (tea.Cmd, bool)
	// Stray takes in an outcome of the dialogs that landed once the dialog that asked for it was
	// no longer open, given the dialog open now, or is nil for dialogs whose outcomes never stray.
	//
	// It reports false for a message that is no such outcome.
	Stray func(msg tea.Msg, open Dialog) bool
}

// Runtime is what the TUI hands each dialog to run its work outside the update loop.
type Runtime struct {
	// Ctx is the context the dialog's work derives from, which ends as the TUI stops.
	Ctx context.Context //nolint:containedctx // The dialogs start their work from the TUI's own context.
	// Run turns work into a command that runs outside the update loop and delivers its message.
	Run ask.Run
	// Now returns the time, which a dialog's countdowns count from.
	Now func() time.Time
}
