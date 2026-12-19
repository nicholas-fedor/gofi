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

// Cells of the unfold board, at 120x36.
const (
	// unfoldRow is the row whose album the pointer rests on.
	unfoldRow = 12
	// unfoldCol is a column of that row's album, which the Tracks board cuts short.
	unfoldCol = 90
)

// unfoldBoard builds the Tracks board with the pointer resting on a cut album, which unfolds in
// full.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func unfoldBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := tracksBoard(t, board, width, height)
	r.Send(tea.MouseMotionMsg{X: unfoldCol, Y: unfoldRow, Button: tea.MouseNone, Mod: 0})

	return r
}

// TestUnfold covers a cut text under the pointer:
//   - it unfolds in full once the pointer rests, on surface-alt with a cell of it after the text.
//   - a key folds it again.
//   - a text drawn whole does not unfold.
func TestUnfold(t *testing.T) {
	t.Parallel()

	th := designtest.Palette(t).Theme

	synctest.Test(t, func(t *testing.T) {
		r := unfoldBoard(t, "tracks-120x36-unfold", 120, 36)
		cv := r.Screen().Frame()

		line := strings.Split(cv.Plain(), "\n")[unfoldRow]
		require.Contains(t, line, "Selected Ambient Works 85–92 ", "the album unfolds")

		start := columnOf(t, line, "Selected", 0)
		assert.Equal(t, th.Color(theme.SurfaceAlt), cv.StyleAt(start, unfoldRow).BG)
		assert.Equal(t, th.Color(theme.SurfaceAlt), cv.StyleAt(start+28, unfoldRow).BG, "a cell after the text")

		r.Press(keymap.Down)
		assert.Contains(t, r.Screen().Frame().Plain(), "Selected Ambient Works 85…", "a key folds it")

		// Aphex Twin, the artist of the same row, fits its column.
		r.Send(tea.MouseMotionMsg{X: 62, Y: unfoldRow, Button: tea.MouseNone, Mod: 0})
		assert.Contains(t, r.Screen().Frame().Plain(), "Selected Ambient Works 85…", "a whole text has nothing to unfold")
	})
}
