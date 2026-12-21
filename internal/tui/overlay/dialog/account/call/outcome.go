// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package call

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// TestedMsg delivers the outcome of testing a login.
type TestedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Found is what the login found.
	Found signin.Result
	// Gen is the call's number.
	Gen uint64
}

// StartedMsg delivers the outcome of starting a sign-in that waits on the user.
type StartedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Flow is the sign-in, waiting for approval, or nil.
	Flow signin.Flow
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Name is the name the new source takes, or "" for one named after its sign-in, or a source
	// signed in to again.
	Name string
	// Prompt is the sign-in's first step. It has the code the user approves and how long it is
	// valid, or the page the browser opens and the paste that approves it too.
	Prompt signin.Prompt
	// Gen is the call's number.
	Gen uint64
}

// The outcomes identify the dialog that asked.
var (
	_ dialog.Outcome = (*TestedMsg)(nil)
	_ dialog.Outcome = (*StartedMsg)(nil)
)

// Call returns the dialog that asked for a test of a login, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m TestedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for a start of a sign-in, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m StartedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Stray closes the sign-in of a start that ended after its dialog closed. Without that, its code
// would wait on nothing and its listener for the browser would run with no dialog.
//
// The dialog that started it, while it still shows, takes it in itself.
//
// Parameters:
//   - msg: the message.
//   - open: the dialog that shows, or nil.
//
// Returns:
//   - bool: whether the message was the start of an account dialog.
func Stray(msg tea.Msg, open dialog.Dialog) bool {
	started, ok := msg.(StartedMsg)
	if !ok {
		return false
	}

	if started.Flow != nil && (started.Owner == nil || open == nil || started.Owner != any(open)) {
		_ = started.Flow.Close()
	}

	return true
}

// Drop closes the sign-in of a start the dialog stopped waiting for. Without that, the code it gave
// would wait on nothing and its listener for the browser would keep running.
//
// Parameters:
//   - msg: the outcome the dialog dropped.
func Drop(msg tea.Msg) {
	if started, ok := msg.(StartedMsg); ok && started.Flow != nil {
		_ = started.Flow.Close()
	}
}
