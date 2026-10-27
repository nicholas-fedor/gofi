// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// startedMsg delivers the outcome of starting a plex.tv sign-in.
type startedMsg struct {
	// err is the failure, or nil.
	err error
	// flow is the sign-in, past its code, or nil.
	flow signin.Flow
	// owner is the dialog that asked.
	owner any
	// prompt is the code and how long it stays valid.
	prompt signin.Prompt
	// gen is the call's number.
	gen uint64
}

// approvedMsg delivers the servers to choose from once the user approved the code.
type approvedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner any
	// choose offers the servers to choose from.
	choose signin.Choose
	// gen is the call's number.
	gen uint64
}

// tickMsg moves the countdown of the code on by a second.
type tickMsg struct {
	// owner is the dialog whose countdown it is.
	owner any
	// gen is the wait's number.
	gen uint64
}

// The outcomes name the dialog that asked.
var (
	_ dialog.Outcome = (*startedMsg)(nil)
	_ dialog.Outcome = (*approvedMsg)(nil)
	_ dialog.Outcome = (*tickMsg)(nil)
)

// Call returns the dialog that asked for a start of a plex.tv sign-in, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m startedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for a wait for a plex.tv approval, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m approvedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for a tick of the Link Plex countdown, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m tickMsg) Call() (any, uint64) {
	return m.owner, m.gen
}
