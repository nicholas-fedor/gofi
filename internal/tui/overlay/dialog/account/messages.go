// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// testedMsg delivers the outcome of testing a login.
type testedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// found is what the login found.
	found signin.Result
	// gen is the call's number.
	gen uint64
}

// startedMsg delivers the outcome of starting a sign-in that waits on a code or for the browser.
type startedMsg struct {
	// err is the failure, or nil.
	err error
	// flow is the sign-in, waiting for approval, or nil.
	flow signin.Flow
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// name is the name the new source takes, or "" for one named after its sign-in, or a source
	// signed in to again.
	name string
	// prompt is the sign-in's first step: the code the user approves and how long it stays
	// valid, or the page the browser opens and the paste that approves it too.
	prompt signin.Prompt
	// gen is the call's number.
	gen uint64
}

// pastedMsg delivers the outcome of trading the address the browser ended on for the sign-in's
// approval.
type pastedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// gen is the paste's number.
	gen uint64
}

// approvedMsg delivers the options to choose from once the user approved the code.
type approvedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// choose offers the options to choose from.
	choose signin.Choose
	// gen is the call's number.
	gen uint64
}

// tickMsg moves the countdown of a code on by a second.
type tickMsg struct {
	// owner is the dialog whose countdown it is.
	owner any
	// gen is the wait's number.
	gen uint64
}

// The outcomes name the dialog that asked.
var (
	_ dialog.Outcome = (*testedMsg)(nil)
	_ dialog.Outcome = (*startedMsg)(nil)
	_ dialog.Outcome = (*approvedMsg)(nil)
	_ dialog.Outcome = (*tickMsg)(nil)
	_ dialog.Outcome = (*pastedMsg)(nil)
)

// Call returns the dialog that asked for a test of a login, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m testedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for a start of a sign-in that waits on a code, and the
// call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m startedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for a wait for an approval, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m approvedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for a paste, and the paste's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the paste's number.
func (m pastedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog whose countdown ticks, and the wait's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the wait's number.
func (m tickMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// endOf returns whether a message ends an add, a sign-in, a save or a rename, whether that call
// was an edit's, and the failure it carries.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - edit: whether the call was an edit's, a save or a rename.
//   - known: whether the message ends such a call.
//   - err: the call's failure, or nil.
//
//nolint:nonamedreturns // Same-type returns need names.
func endOf(msg tea.Msg) (edit, known bool, err error) {
	switch msg := msg.(type) {
	case signindialog.ServerAddedMsg:
		return false, true, msg.Err
	case signindialog.SourceEditedMsg:
		return true, true, msg.Err
	case signindialog.SourceRenamedMsg:
		return true, true, msg.Err
	default:
		return false, false, nil
	}
}
