// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ask

import "github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"

// EditThemeMsg asks for the theme editor on a theme.
type EditThemeMsg struct {
	// Theme is the theme the editor starts from.
	Theme *theme.Theme
	// InPlace reports whether the editor changes the theme itself, with a save that writes over the
	// theme's file. Otherwise it changes a copy.
	InPlace bool
}

// ImportThemeMsg asks for the Import theme dialog.
type ImportThemeMsg struct{}

// ThemeSavedMsg delivers the outcome of saving the theme the editor made or changed. A theme saved
// joins the themes the TUI paints with whether the editor still shows or not.
type ThemeSavedMsg struct {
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

// ThemeKeptMsg delivers the outcome of keeping an imported theme. A theme kept joins the themes the
// TUI paints with whether the dialog still shows or not.
type ThemeKeptMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Kept is the theme kept.
	Kept *theme.Theme
	// Gen is the call's number in its dialog.
	Gen uint64
}

// ThemeExportedMsg reports the export of the theme under the cursor, which the caller reports in a
// toast whether the view still shows or not.
type ThemeExportedMsg struct {
	// Err is why the theme was not written, or nil.
	Err error
	// Name is the theme's name.
	Name string
	// Path is where the theme went.
	Path string
}

// Call returns the editor that asked for the save, and the save's number.
//
// Returns:
//   - any: the editor.
//   - uint64: the save's number.
func (m ThemeSavedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for a keep of an imported theme, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m ThemeKeptMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}
