// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Drawer is a dialog drawn in the middle of an area, as the open dialog and the Welcome dialog
// are.
type Drawer interface {
	// Draw draws the dialog in the middle of area.
	Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette)
}

// Dialog is the open dialog, such as a dialog of the add and link flows. It shows over the screen
// and takes every key press and paste but ctrl+c while it is open, in the compact and full
// layouts.
type Dialog interface {
	Drawer

	// Key handles a key press and reports whether the dialog closed.
	Key(key, text string) (tea.Cmd, bool)
	// Land takes in the outcome of one of the dialog's calls, returns the command it starts,
	// and reports whether the dialog closed and whether the message was the dialog's.
	Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool)
	// Click focuses the control at a place in the focus order, presses it when it is a button,
	// and reports whether the dialog closed.
	Click(at int) (tea.Cmd, bool)
	// Paste puts pasted text into the field in focus and returns the command it starts.
	Paste(text string) tea.Cmd
	// Release drops what the dialog holds that must not outlive it, such as a password.
	Release()
}
