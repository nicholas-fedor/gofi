// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// SavedMsg delivers the outcome of saving the theme the editor made or changed. A theme saved
// joins the themes the TUI paints with whether the editor still shows or not.
type SavedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the editor that asked, which alone takes the outcome.
	Owner any
	// Saved is the theme saved.
	Saved *theme.Theme
	// Path is the file the theme went to, or "" when it was not saved.
	Path string
	// Gen is the save's number in its editor.
	Gen uint64
}

// The save of a theme names the editor that asked.
var _ dialog.Outcome = SavedMsg{}

// Call returns the editor that asked for the save, and the save's number.
//
// Returns:
//   - any: the editor.
//   - uint64: the save's number.
func (m SavedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}
