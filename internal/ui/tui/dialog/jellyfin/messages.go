// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// startedMsg delivers the outcome of starting a Quick Connect sign-in.
type startedMsg struct {
	// err is the failure, or nil.
	err error
	// flow is the sign-in, waiting for approval, or nil.
	flow signin.Flow
	// owner is the dialog that asked.
	owner any
	// code is the code the user approves in Jellyfin.
	code string
	// gen is the call's number.
	gen uint64
}

// A start names the dialog that asked.
var _ dialog.Outcome = (*startedMsg)(nil)

// Call returns the dialog that asked for a start of Quick Connect, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m startedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}
