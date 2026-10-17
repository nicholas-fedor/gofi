// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// dialogArea returns the part of the window the dialogs and the help overlay show over. In the
// full layout it is every row above the player, across the whole width, as the boards place
// them. In the compact layout it is the inside of the main panel, below the header and the tab
// strip, so a box never mixes its corners with the panel's.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - layout.Rect: the area.
func dialogArea(width, height int) layout.Rect {
	if layout.For(width, height) == layout.Compact {
		panel := mainPanelRect(width, height)

		return layout.Rect{
			Col: panel.Col + 1, Row: panel.Row + 1, Width: panel.Width - style.BorderCells,
			Height: panel.Height - style.BorderCells,
		}
	}

	return layout.Rect{Col: 0, Row: 0, Width: width, Height: height - playerRows(layout.For(width, height))}
}

// dialogShows reports whether the open flow dialog shows in a window: in the compact and full
// layouts, or only in the full layout for a [dialog.FullOnly].
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - bool: whether a flow dialog is open and shows.
func (vw *view) dialogShows(width, height int) bool {
	if vw.dialog == nil {
		return false
	}

	return dialog.Shows(vw.dialog, layout.For(width, height))
}
