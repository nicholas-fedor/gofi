// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// Cells of the full layout the focus tests read.
const (
	// mainCol is the main panel's left border, right of the sidebar.
	mainCol = layout.SidebarWidth
	// radioRow is the sidebar's Radio row, the fifth view.
	radioRow = 6
	// albumsRow is the sidebar's Albums row, the second view.
	albumsRow = 3
)

// TestSidebarFocusLook covers the sidebar focus board's styles at 120x36 and 200x50:
//   - the sidebar's border in border-focus, with its title bold in the accent.
//   - the main panel's border in border, with its title bold in text-muted.
//   - the cursor's row in the selection colors without the marker.
//   - the open view's row with the marker.
//   - the main panel's cursor in its own colors.
//
// The Up next panel keeps the colors of a panel without focus.
func TestSidebarFocusLook(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {200, 50}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Parallel()

			pal := designtest.Palette(t)
			board := "albums-120x36-sidebar-focus"
			cv := drawn(t, buildOf(t, board), board, size[0], size[1], nil)
			selected := pal.Style(theme.SelectionFg, theme.SelectionBg, false)

			assert.Equal(t, pal.Style(theme.BorderFocus, theme.Surface, false), cv.StyleAt(0, fullTop))
			assert.Equal(t, pal.Style(theme.Accent, theme.Surface, true), cv.StyleAt(layout.Margin+1, fullTop))
			assert.Equal(t, pal.Style(theme.Border, theme.Background, false), cv.StyleAt(mainCol, fullTop))
			assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, true), cv.StyleAt(mainCol+layout.Margin+1, fullTop))

			assert.Equal(t, selected, cv.StyleAt(1, radioRow), "no marker on the cursor's row")
			assert.Equal(t, selected, cv.StyleAt(3, radioRow), "the icon, two cells in")
			assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(5, radioRow), "the name, four cells in")
			assert.Equal(t, pal.Style(theme.Accent, theme.SelectionBg, false), cv.StyleAt(1, albumsRow), "the open view's marker")

			assert.Equal(t, pal.Theme.Color(theme.SelectionBg), cv.StyleAt(mainCol+2, radioRow).BG,
				"the main panel's cursor keeps its colors")

			if layout.ShowsUpNext(size[0], size[1]) {
				assert.Equal(t, pal.Style(theme.Border, theme.Surface, false), cv.StyleAt(size[0]-upNextWidth, fullTop))
			}
		})
	}
}

// TestUpNextFocusEmpty covers the Up next panel with focus over an empty queue, which shows the
// focus colors with no cursor row to draw.
func TestUpNextFocusEmpty(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	board := "albums-200x50-playing"

	// tab from the main panel hands the Up next panel the focus.
	focused := func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		r := buildOf(t, board)(t, board, width, height)
		r.Send(live.StateMsg(playback.State{}))
		r.Press(keymap.NextFocus)

		return r
	}

	cv := drawn(t, focused, board, 200, 50, nil)
	assert.Equal(t, pal.Style(theme.BorderFocus, theme.Surface, false), cv.StyleAt(200-upNextWidth, fullTop),
		"an empty queue still shows the focus")
}
