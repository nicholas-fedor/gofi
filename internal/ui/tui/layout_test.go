// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestModeFor covers the design's breakpoints: full from 120x28, compact from 80x24 below
// that, the mini player down to 30x5, and the too small message below it. The Up next panel
// joins the full layout from 180 columns.
func TestModeFor(t *testing.T) {
	t.Parallel()

	// tests lists a window size with the layout it gets and whether the Up next panel shows.
	tests := []struct {
		width, height int
		mode          layoutMode
		upNext        bool
	}{
		{width: 29, height: 5, mode: modeTooSmall, upNext: false},
		{width: 30, height: 4, mode: modeTooSmall, upNext: false},
		{width: 30, height: 5, mode: modeMini, upNext: false},
		{width: 79, height: 24, mode: modeMini, upNext: false},
		{width: 80, height: 23, mode: modeMini, upNext: false},
		{width: 120, height: 10, mode: modeMini, upNext: false},
		{width: 80, height: 24, mode: modeCompact, upNext: false},
		{width: 119, height: 28, mode: modeCompact, upNext: false},
		{width: 120, height: 27, mode: modeCompact, upNext: false},
		{width: 200, height: 27, mode: modeCompact, upNext: false},
		{width: 120, height: 28, mode: modeFull, upNext: false},
		{width: 120, height: 36, mode: modeFull, upNext: false},
		{width: 179, height: 50, mode: modeFull, upNext: false},
		{width: 180, height: 28, mode: modeFull, upNext: true},
		{width: 200, height: 50, mode: modeFull, upNext: true},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.mode, modeFor(tt.width, tt.height))
			assert.Equal(t, tt.upNext, showsUpNext(tt.width, tt.height))
		})
	}
}

// TestBrowses covers the layouts that draw the main panel, which the tab keys, the source menu
// and the Search view need.
func TestBrowses(t *testing.T) {
	t.Parallel()

	assert.True(t, browses(modeCompact))
	assert.True(t, browses(modeFull))
	assert.False(t, browses(modeMini))
	assert.False(t, browses(modeTooSmall))
}

// TestMainPanelWidth covers the main panel taking the whole window in the compact layout, and
// the window less the sidebar in the full layout, less the Up next panel too from 180 columns.
func TestMainPanelWidth(t *testing.T) {
	t.Parallel()

	assert.Equal(t, compactMinWidth, mainPanelWidth(compactMinWidth, compactMinHeight))
	assert.Equal(t, fullMinWidth-sidebarWidth, mainPanelWidth(fullMinWidth, 36))
	assert.Equal(t, 200-sidebarWidth-upNextWidth, mainPanelWidth(200, 50))
	assert.Equal(t, 37, mainPanelWidth(37, 12), "the mini player has no main panel to take from")
}
