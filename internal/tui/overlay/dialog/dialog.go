// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Dialog is the open dialog, such as a dialog of the add and link flows. It shows over the screen
// and takes every key press and paste but ctrl+c while it is open, in the compact and full
// layouts.
type Dialog interface {
	box.Drawer

	// Key handles a key press and reports whether the dialog closed.
	Key(key, text string) (tea.Cmd, bool)
	// Land takes in the outcome of one of the dialog's calls and returns the command it starts.
	// It reports whether the dialog closed and whether the message was the dialog's.
	Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool)
	// Click focuses the control at a place in the focus order and presses it when it is a
	// button. It reports whether the dialog closed.
	Click(at int) (tea.Cmd, bool)
	// Paste puts pasted text into the field in focus and returns the command it starts.
	Paste(text string) tea.Cmd
	// Release drops what the dialog holds that must not outlive it, such as a password.
	Release()
}

// FullOnly is a dialog too wide for the compact layout, such as the theme editor, which shows
// only in the full layout. A smaller window does not open it, and a toast says how large the
// window must be. A window that shrinks while it shows keeps it with what it holds, drawing
// nothing and taking no key, until the window grows back.
type FullOnly interface {
	// FullOnly names the dialog for the toast that says how large the window must be, such as
	// Theme editor.
	FullOnly() string
}

// OverPanel is a dialog that shows over the main panel of the full layout rather than over the
// screen, as the dialogs of gofi's own playlists do.
type OverPanel interface {
	// OverPanel marks the dialog.
	OverPanel()
}

// Drafter is a dialog that edits a theme, such as the theme editor.
//
// The screen paints in its draft while it is open, and a hidden one with unsaved edits refuses the
// dialogs that would take its place.
type Drafter interface {
	// Draft returns the theme as edited.
	Draft() *theme.Theme
	// Changed reports whether anything changed since the dialog opened.
	Changed() bool
}

// Tagged is a dialog whose zones carry tags of its own, such as the theme editor's
// [EditorZone]s, which it takes the clicks on.
type Tagged interface {
	// ClickTag takes a click on a zone, and reports whether the dialog closed and whether the zone
	// was the dialog's.
	ClickTag(tag any) (cmd tea.Cmd, closed, ok bool)
}

// Shows reports whether a dialog shows in a layout: in the compact and full layouts, or only in
// the full layout for a [FullOnly] dialog.
//
// Parameters:
//   - open: the dialog.
//   - mode: the layout.
//
// Returns:
//   - bool: whether the dialog shows.
func Shows(open Dialog, mode layout.Mode) bool {
	if _, full := open.(FullOnly); full {
		return mode == layout.Full
	}

	return layout.Browses(mode)
}

// ShowsOverPanel reports whether a dialog shows over the main panel in a layout: an
// [OverPanel] dialog does in the full layout.
//
// Parameters:
//   - open: the dialog.
//   - mode: the layout.
//
// Returns:
//   - bool: whether the dialog shows over the main panel.
func ShowsOverPanel(open Dialog, mode layout.Mode) bool {
	_, over := open.(OverPanel)

	return over && mode == layout.Full
}
