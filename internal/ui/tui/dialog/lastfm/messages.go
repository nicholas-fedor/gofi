// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// startedMsg delivers the outcome of starting a Last.fm sign-in.
type startedMsg struct {
	// err is the failure, or nil.
	err error
	// flow is the sign-in, past its page, or nil on a failure.
	flow signin.Flow
	// owner is the dialog that asked.
	owner any
	// page is where the user allows gofi.
	page string
	// gen is the call's number.
	gen uint64
}

// linkedMsg delivers the outcome of the wait for a Last.fm sign-in.
type linkedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner any
	// user is the account linked.
	user string
	// gen is the call's number.
	gen uint64
}

// The dialog's calls name the dialog that asked.
var (
	_ dialog.Outcome = startedMsg{}
	_ dialog.Outcome = linkedMsg{}
)

// Call returns the dialog that asked for the start, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m startedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for the wait, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m linkedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}
