// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Cells of the hover board, at 120x36.
const (
	// hoverRow is the row of Dummy, the album under the pointer.
	hoverRow = 5
	// hoverCol is a column of Dummy's title.
	hoverCol = 30
)

// hoverBoard builds the board of the local files' albums with the pointer over Dummy, the second
// album, whose row lifts.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func hoverBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := localAlbumsBoard()(t, board, width, height)
	r.Send(tea.MouseMotionMsg{X: hoverCol, Y: hoverRow, Button: tea.MouseNone, Mod: 0})

	return r
}

// TestHoverLifts covers the zone under the pointer lifting a step, as the hover board and the
// controls board's HOVER legend draw it:
//   - a row on the background takes the surface, and the cursor row and the rows around keep
//     their look.
//   - a sidebar row on the surface takes surface-alt.
//   - a button on surface-alt takes accent text.
//   - nothing lifts once the terminal loses focus, until the pointer moves again.
func TestHoverLifts(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	th := pal.Theme

	synctest.Test(t, func(t *testing.T) {
		r := hoverBoard(t, "albums-120x36-hover", 120, 36)
		cv := r.Screen().Frame()

		assert.Equal(t, th.Color(theme.Surface), cv.StyleAt(hoverCol, hoverRow).BG, "Dummy lifts")
		assert.Equal(t, th.Color(theme.Text), cv.StyleAt(hoverCol, hoverRow).FG, "its text keeps its color")
		assert.Equal(t, th.Color(theme.Background), cv.StyleAt(hoverCol, hoverRow-1).BG, "Mezzanine does not")
		assert.Equal(t, th.Color(theme.SelectionBg), cv.StyleAt(hoverCol, hoverRow+1).BG,
			"the cursor row keeps its look")

		// Tracks, in the sidebar.
		r.Send(tea.MouseMotionMsg{X: 6, Y: 4, Button: tea.MouseNone, Mod: 0})

		cv = r.Screen().Frame()
		assert.Equal(t, th.Color(theme.SurfaceAlt), cv.StyleAt(6, 4).BG, "the sidebar row lifts")
		assert.Equal(t, th.Color(theme.Background), cv.StyleAt(hoverCol, hoverRow).BG, "Dummy is down again")

		grid := columnOf(t, strings.Split(cv.Plain(), "\n")[1], "Grid", 0)
		button := cv.StyleAt(grid, 1)
		require.Equal(t, th.Color(theme.SurfaceAlt), button.BG, "the Grid button is on surface-alt")

		r.Send(tea.MouseMotionMsg{X: grid, Y: 1, Button: tea.MouseNone, Mod: 0})

		cv = r.Screen().Frame()
		assert.Equal(t, th.Color(theme.Accent), cv.StyleAt(grid, 1).FG, "the Grid button's text takes the accent")

		r.Send(tea.BlurMsg{})
		assert.Equal(t, button, r.Screen().Frame().StyleAt(grid, 1), "nothing lifts without focus")
	})
}

// TestHoverMoves covers which moves of the pointer pass the filter, and what lifts while a menu is
// open:
//   - a move within the zone under the pointer is dropped, and one into another zone passes.
//   - while the sort menu is open, its cursor follows the pointer and no row lifts.
func TestHoverMoves(t *testing.T) {
	t.Parallel()

	th := designtest.Palette(t).Theme

	synctest.Test(t, func(t *testing.T) {
		r := hoverBoard(t, "albums-120x36-hover", 120, 36)
		screen := r.Screen()

		assert.Nil(t, screen.Filter(tea.MouseMotionMsg{X: hoverCol + 10, Y: hoverRow, Button: tea.MouseNone, Mod: 0}),
			"a move along Dummy's row is dropped")
		assert.NotNil(t, screen.Filter(tea.MouseMotionMsg{X: hoverCol, Y: hoverRow + 2, Button: tea.MouseNone, Mod: 0}),
			"a move onto another row passes")

		r.Press(keymap.SortMenu)
		r.Send(tea.MouseMotionMsg{X: hoverCol, Y: hoverRow + 20, Button: tea.MouseNone, Mod: 0})
		assert.Equal(t, th.Color(theme.Background), screen.Frame().StyleAt(hoverCol, hoverRow+20).BG,
			"no row lifts under an open menu")
	})
}
