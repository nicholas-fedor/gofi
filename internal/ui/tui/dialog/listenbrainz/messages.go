// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import "github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"

// linkedMsg delivers the outcome of linking ListenBrainz.
type linkedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner any
	// gen is the link's number.
	gen uint64
}

// A link names the dialog that asked.
var _ dialog.Outcome = linkedMsg{}

// Call returns the dialog that asked for the link, and the link's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the link's number.
func (m linkedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}
