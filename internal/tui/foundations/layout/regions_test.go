// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package layout

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPanelHeight covers the main panel taking the same rows in both layouts that draw it. It takes
// 17 rows at 80x24 and 29 at 120x36, with as many rows above and below it in each.
func TestPanelHeight(t *testing.T) {
	t.Parallel()

	assert.Equal(t, compactTop+CompactPlayerRows, FullTop+NowPlayingRows,
		"the full layout keeps as many rows above and below the panel as the compact one")
	assert.Equal(t, 17, PanelHeight(24))
	assert.Equal(t, 29, PanelHeight(36))
}

// TestMainPanel covers the main panel, which takes the whole window below the tab strip in the
// compact layout and the window below the header without the sidebar in the full layout. From 180
// columns it leaves the Up next panel too.
func TestMainPanel(t *testing.T) {
	t.Parallel()

	assert.Equal(t, Rect{Col: 0, Row: 2, Width: 80, Height: 17}, MainPanel(80, 24))
	assert.Equal(t, Rect{Col: SidebarWidth, Row: 1, Width: 120 - SidebarWidth, Height: 29}, MainPanel(120, 36))
	assert.Equal(t, 200-SidebarWidth-UpNextWidth, MainPanel(200, 50).Width)
	assert.Equal(t, 37, MainPanel(37, 12).Width, "the mini player has no main panel to take from")
}

// TestPlayerInset covers the player lining up under the divider label from 80 columns.
func TestPlayerInset(t *testing.T) {
	t.Parallel()

	assert.Equal(t, Margin, PlayerInset(LabelMinWidth-1))
	assert.Equal(t, playerLabelInset, PlayerInset(LabelMinWidth))
}
