// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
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

// startedMsg delivers the outcome of starting a sign-in that waits on a code.
type startedMsg struct {
	// err is the failure, or nil.
	err error
	// flow is the sign-in, waiting for approval, or nil.
	flow signin.Flow
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// code is the code the user approves.
	code string
	// gen is the call's number.
	gen uint64
}

// A test and a start name the dialog that asked.
var (
	_ dialog.Outcome = (*testedMsg)(nil)
	_ dialog.Outcome = (*startedMsg)(nil)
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
