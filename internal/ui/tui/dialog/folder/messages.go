// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import "github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"

// checkedMsg delivers whether the path of the Add folder dialog names a folder.
type checkedMsg struct {
	// err is why the path names no folder, or nil.
	err error
	// owner is the dialog that asked.
	owner any
	// root is the folder, expanded as the music folders setting stores it.
	root string
	// gen is the check's number.
	gen uint64
}

// A check names the dialog that asked.
var _ dialog.Outcome = checkedMsg{}

// Call returns the dialog that asked for the check, and the check's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the check's number.
func (m checkedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}
