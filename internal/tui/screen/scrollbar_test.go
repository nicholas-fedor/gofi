// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// Cells of the Albums list's scrollbar at 120x36: the gutter column and its first and last rows.
const (
	// barCol is the column of the scrollbar.
	barCol = 118
	// barTop is the scrollbar's first row, beside the list's first row.
	barTop = 4
	// barBottom is the scrollbar's last row.
	barBottom = 28
	// footerRow is the row of the Albums panel's bottom border, which shows the visible range.
	footerRow = 29
)

// footer returns the visible range the Albums panel's bottom border shows, such as 1–25 of 1,046.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the range.
func footer(t *testing.T, r *mouseRig) string {
	t.Helper()

	line := r.Lines()[footerRow]
	fields := strings.Fields(strings.Trim(line, "─╰╯ "))
	require.NotEmpty(t, fields, "the bottom border shows a range")

	return strings.Join(fields[len(fields)-3:], " ")
}

// TestScrollbarMouse covers the Albums list's scrollbar with the mouse:
//   - a press on the track below the thumb jumps to the last window.
//   - a drag of the thumb keeps it under the pointer and moves the window with it.
//   - a step of the wheel over the bar scrolls 3 rows.
//
// The cursor stays on Moon Safari, which a click picked first, through each, out of view and back.
func TestScrollbarMouse(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		require.Equal(t, "1–25 of 1,046", footer(t, r))
		require.Equal(t, "▐", string([]rune(r.Lines()[barTop])[barCol]), "the bar shows")
		r.Click(r.Cell("Moon Safari"))
		synctest.Wait()
		require.True(t, selected(t, r.Rig, "Moon Safari"))

		r.Send(tea.MouseClickMsg{X: barCol, Y: barBottom, Button: tea.MouseLeft, Mod: 0})
		r.Send(tea.MouseReleaseMsg{X: barCol, Y: barBottom, Button: tea.MouseLeft, Mod: 0})
		synctest.Wait()
		assert.Equal(t, "1,022–1,046 of 1,046", footer(t, r), "the last window")

		r.Send(tea.MouseClickMsg{X: barCol, Y: barBottom, Button: tea.MouseLeft, Mod: 0})
		r.Send(tea.MouseMotionMsg{X: barCol, Y: barTop + 1, Button: tea.MouseLeft, Mod: 0})
		r.Send(tea.MouseReleaseMsg{X: barCol, Y: barTop + 1, Button: tea.MouseLeft, Mod: 0})
		synctest.Wait()
		assert.Equal(t, "1–25 of 1,046", footer(t, r), "the thumb dragged back to the top")
		assert.True(t, selected(t, r.Rig, "Moon Safari"), "the cursor stayed on its album")

		r.Wheel(barCol, barTop+10, tea.MouseWheelDown)
		synctest.Wait()
		assert.Equal(t, "4–28 of 1,046", footer(t, r), "3 rows down")

		r.Wheel(barCol, barTop+10, tea.MouseWheelUp)
		synctest.Wait()
		assert.Equal(t, "1–25 of 1,046", footer(t, r))
	})
}

// TestUpNextScrollbarMouse covers a press on the track of the Up next panel's scrollbar, at the
// foot of the track, showing the last entries of a queue longer than the panel.
func TestUpNextScrollbarMouse(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 200, 50)
		r.Send(live.StateMsg(longQueue(80, 40)))
		require.Contains(t, r.Lines()[fullTop+1], "Track 36", "the panel follows the current entry")

		// The bar takes the last column inside the panel's right border. The panel shows 41
		// entries.
		col, bottom := 200-2, fullTop+41
		require.Equal(t, "▐", string([]rune(r.Lines()[bottom])[col]), "the bar shows")

		r.Send(tea.MouseClickMsg{X: col, Y: bottom, Button: tea.MouseLeft, Mod: 0})
		r.Send(tea.MouseReleaseMsg{X: col, Y: bottom, Button: tea.MouseLeft, Mod: 0})
		assert.Contains(t, r.Lines()[fullTop+1], "Track 40", "the last 41 of 80 entries")
		assert.Contains(t, r.Lines()[bottom], "Track 80")
	})
}
