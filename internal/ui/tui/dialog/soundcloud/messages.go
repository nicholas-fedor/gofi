// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// AddedMsg delivers the outcome of adding a SoundCloud source, or of signing in to one again. A
// source added or signed in to changes the sources whether its dialog still shows or not.
type AddedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked.
	Owner any
	// Source is the source the TUI lists.
	Source source.Connection
	// Gen is the call's number.
	Gen uint64
	// Relinked reports whether the user signed in to a source already added.
	Relinked bool
}

// RenamedMsg delivers the outcome of renaming a SoundCloud source. A renamed source changes the
// sources whether its dialog still shows or not.
type RenamedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked.
	Owner any
	// Key is the source's key.
	Key string
	// Account is the source's account under its new name.
	Account accounts.Account
	// Gen is the call's number.
	Gen uint64
}

// startedMsg delivers the outcome of starting a SoundCloud sign-in.
type startedMsg struct {
	// err is the failure, or nil.
	err error
	// flow is the sign-in, past its first step, or nil when it did not start.
	flow signin.Flow
	// owner is the dialog that asked.
	owner any
	// prompt is the sign-in's first step.
	prompt signin.Prompt
	// gen is the call's number.
	gen uint64
}

// pastedMsg delivers the outcome of a pasted address.
type pastedMsg struct {
	// err is the failure, or nil once the sign-in is approved.
	err error
	// owner is the dialog that asked.
	owner any
	// gen is the paste's number.
	gen uint64
}

// The outcomes name the dialog that asked.
var (
	_ dialog.Outcome = (*AddedMsg)(nil)
	_ dialog.Outcome = (*RenamedMsg)(nil)
	_ dialog.Outcome = (*startedMsg)(nil)
	_ dialog.Outcome = (*pastedMsg)(nil)
)

// Call returns the dialog that asked for the add, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
//
//nolint:gocritic // Messages travel by value, and dialog.Claim asserts the value.
func (m AddedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for the rename, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m RenamedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for the start, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m startedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for the paste, and the paste's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the paste's number.
func (m pastedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// StopStrayStart stops listening for a SoundCloud sign-in that started for a dialog no longer
// open, so no listener outlives its dialog. The open dialog takes in its own start.
//
// Parameters:
//   - msg: the message.
//   - open: the open dialog, or nil.
//
// Returns:
//   - bool: whether the message is the start of a SoundCloud sign-in.
func StopStrayStart(msg tea.Msg, open dialog.Dialog) bool {
	started, ok := msg.(startedMsg)
	if !ok {
		return false
	}

	if started.flow != nil && (started.owner == nil || open == nil || started.owner != any(open)) {
		_ = started.flow.Close()
	}

	return true
}
