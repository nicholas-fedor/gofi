// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// fullDialog is a flow dialog too wide for the compact layout, such as the theme editor, which
// shows only in the full layout. In a smaller window it is kept with what it holds, but draws
// nothing and takes no key, and it shows again once the window grows back.
type fullDialog interface {
	// fullOnly marks the dialog.
	fullOnly()
}

// The dialogs name their blank rows, so a short area leaves those out first, and the theme
// editor draws Discard changes over itself.
var (
	_ dialog.GapLister  = (*folderDialog)(nil)
	_ dialog.GapLister  = (*importDialog)(nil)
	_ dialog.GapLister  = (*jellyfinDialog)(nil)
	_ dialog.GapLister  = (*keyringDialog)(nil)
	_ dialog.GapLister  = (*lastfmDialog)(nil)
	_ dialog.GapLister  = (*listenBrainzDialog)(nil)
	_ dialog.GapLister  = (*nameDialog)(nil)
	_ dialog.GapLister  = (*plexDialog)(nil)
	_ dialog.GapLister  = (*plexEditDialog)(nil)
	_ dialog.GapLister  = (*stationDialog)(nil)
	_ dialog.GapLister  = (*subsonicDialog)(nil)
	_ dialog.GapLister  = (*subsonicEditDialog)(nil)
	_ dialog.GapLister  = (*themeEditor)(nil)
	_ dialog.GapLister  = (*themeImportDialog)(nil)
	_ dialog.GapLister  = (*welcomeState)(nil)
	_ dialog.GapLister  = (*youtubeDialog)(nil)
	_ dialog.OverDrawer = (*themeEditor)(nil)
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
// layouts, or only in the full layout for a fullDialog.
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

	if _, full := vw.dialog.(fullDialog); full {
		return layout.For(width, height) == layout.Full
	}

	return layout.Browses(layout.For(width, height))
}
