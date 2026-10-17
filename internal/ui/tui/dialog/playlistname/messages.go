// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import "github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"

// savedMsg delivers how a name dialog's save went.
type savedMsg struct {
	// err is why the name was not kept, or nil.
	err error
	// owner is the dialog that asked.
	owner any
	// name is the name as the dialog sent it.
	name string
	// gen is the save's number.
	gen uint64
}

// A save names the dialog that asked.
var _ dialog.Outcome = savedMsg{}

// Call returns the dialog that asked for the save, and the save's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the save's number.
func (m savedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}
