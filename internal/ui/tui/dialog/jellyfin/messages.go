// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// startedMsg delivers the outcome of starting a Quick Connect sign-in.
type startedMsg struct {
	// err is the failure, or nil.
	err error
	// qc is the sign-in.
	qc *jellyfin.QuickConnect
	// owner is the dialog that asked.
	owner any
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
