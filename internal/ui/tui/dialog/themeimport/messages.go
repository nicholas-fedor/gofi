// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// tickMsg delivers the end of the pause after the file's path changed.
type tickMsg struct {
	// owner is the dialog that waits.
	owner any
	// gen is the change's number.
	gen uint64
}

// readMsg delivers a theme file read for import.
type readMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner any
	// imported is the file read, or nil.
	imported *theme.Imported
	// gen is the call's number.
	gen uint64
}

// KeptMsg delivers the outcome of keeping an imported theme. A theme kept joins the themes the
// TUI paints with whether the dialog still shows or not.
type KeptMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Kept is the theme kept.
	Kept *theme.Theme
	// Gen is the call's number in its dialog.
	Gen uint64
}

// The dialog's calls name the dialog that asked.
var (
	_ dialog.Outcome = tickMsg{}
	_ dialog.Outcome = readMsg{}
	_ dialog.Outcome = KeptMsg{}
)

// Call returns the dialog that asked for a keep of an imported theme, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m KeptMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for a read of a theme file, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m readMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for the pause after the theme file changed, and the call's
// number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m tickMsg) Call() (any, uint64) {
	return m.owner, m.gen
}
