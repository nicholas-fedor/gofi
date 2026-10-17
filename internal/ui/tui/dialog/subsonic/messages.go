// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// testedMsg delivers the outcome of testing a Subsonic login.
type testedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// login is what the server reported.
	login subsonic.Login
	// gen is the call's number.
	gen uint64
}

// A test names the dialog that asked.
var _ dialog.Outcome = (*testedMsg)(nil)

// Call returns the dialog that asked for a test of a Subsonic login, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m testedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}
