// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestPanelHeight covers the main panel taking the same rows in both layouts that draw it: 17 rows
// at 80x24 and 29 at 120x36, as the boards show, with as many rows above and below it in each.
func TestPanelHeight(t *testing.T) {
	t.Parallel()

	assert.Equal(t, compactTop+compactPlayerRows, fullTop+nowPlayingRows,
		"the full layout keeps as many rows above and below the panel as the compact one")
	assert.Equal(t, 17, PanelHeight(24))
	assert.Equal(t, 29, PanelHeight(36))
	assert.Equal(t, 27, UpNextRows(36))
}

// TestMainPanel covers the main panel taking the whole window below the tab strip in the compact
// layout, and the window less the sidebar below the header in the full layout, less the Up next
// panel too from 180 columns.
func TestMainPanel(t *testing.T) {
	t.Parallel()

	assert.Equal(t, layout.Rect{Col: 0, Row: 2, Width: 80, Height: 17}, MainPanel(80, 24))
	assert.Equal(t, layout.Rect{Col: layout.SidebarWidth, Row: 1, Width: 120 - layout.SidebarWidth, Height: 29},
		MainPanel(120, 36))
	assert.Equal(t, 200-layout.SidebarWidth-upNextWidth, MainPanel(200, 50).Width)
	assert.Equal(t, 37, MainPanel(37, 12).Width, "the mini player has no main panel to take from")
}

// TestDialogArea covers where the dialogs show: inside the main panel in the compact layout, and
// over every row above the player in the full layout and below it.
func TestDialogArea(t *testing.T) {
	t.Parallel()

	assert.Equal(t, layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15}, DialogArea(80, 24))
	assert.Equal(t, layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, DialogArea(120, 36))
	assert.Equal(t, layout.Rect{Col: 0, Row: 0, Width: 37, Height: 7}, DialogArea(37, 12))
}
