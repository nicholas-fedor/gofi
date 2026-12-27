// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
)

// Cell size of the pixel tests' terminal.
const (
	// cellWidth is a cell's width in pixels.
	cellWidth = 12
	// cellHeight is a cell's height in pixels.
	cellHeight = 24
)

// pixelsOn answers the TUI's probe as a terminal that reports the pointer in pixels does. It
// tells the cell size and that it knows the mode. The TUI turns the mode on after its wait, and
// the terminal says it is on.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
func pixelsOn(t *testing.T, r *mouseRig) {
	t.Helper()

	require.Contains(t, r.Run(r.Screen().Init()), ansi.RequestModeMouseExtSgrPixel, "the TUI asks")

	r.Send(uv.CellSizeEvent{Width: cellWidth, Height: cellHeight})

	turned := r.Send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeReset})
	require.Contains(t, turned, ansi.SetModeMouseExtSgrPixel, "the TUI turns pixel reports on after its wait")

	r.Send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeSet})
}

// at returns a pointer report at a point of a cell, in pixels as the decoder passes them on, one
// less than the terminal sends.
//
// Parameters:
//   - col: the cell's column.
//   - row: the cell's row.
//   - dy: how many pixels below the cell's top.
//
// Returns:
//   - tea.Mouse: the report.
func at(col, row, dy int) tea.Mouse {
	return tea.Mouse{X: col*cellWidth + cellWidth/2 - 1, Y: row*cellHeight + dy - 1, Button: tea.MouseLeft, Mod: 0}
}

// TestPixelReports covers a terminal that reports the pointer in pixels, over the Albums list:
//   - a resize requests the cell size again, since the font size may have changed.
//   - a click acts on the cell its pixels are in.
//   - a drag of the scrollbar's thumb follows the pointer within a cell. A move of six pixels down
//     moves the window 11 rows, where a cell moves it about 44.
//   - a motion that leaves the dragged thumb's window as it is, or stays in its cell, reaches
//     nothing, and one into another cell reaches the TUI in cells.
//   - gofi turns pixel reports off as it leaves the terminal, and a TUI that opens on another
//     terminal starts in cells.
func TestPixelReports(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		pixelsOn(t, r)

		resized := r.Send(tea.WindowSizeMsg{Width: 120, Height: 36})
		assert.Contains(t, resized, graphics.CellQuery, "a resize asks the cell size again")

		col, row := r.Cell("Moon Safari")
		r.Send(tea.MouseClickMsg(at(col, row, 10)))
		r.Send(tea.MouseReleaseMsg(at(col, row, 10)))
		assert.True(t, selected(t, r.Rig, "Moon Safari"), "the click lands on the row")

		press := at(barCol, barTop, 10)
		r.Send(tea.MouseClickMsg(press))
		assert.Equal(t, "1–25 of 1,046", footer(t, r), "a press on the thumb keeps the window")

		press.Y += 6
		r.Send(tea.MouseMotionMsg(press))
		assert.Equal(t, "12–36 of 1,046", footer(t, r), "six pixels down")

		assert.Nil(t, r.Screen().Filter(tea.MouseMotionMsg(press)), "the same place reaches nothing")

		press.Y -= 6
		r.Send(tea.MouseMotionMsg(press))
		r.Send(tea.MouseReleaseMsg(press))
		assert.Equal(t, "1–25 of 1,046", footer(t, r), "back where the press began")
		assert.True(t, selected(t, r.Rig, "Moon Safari"), "the cursor stays on its album")

		inCell := at(col, row, 3)
		inCell.Button = tea.MouseNone
		require.NotNil(t, r.Screen().Filter(tea.MouseMotionMsg(inCell)), "the motion back to the row")

		inCell.Y += 5
		assert.Nil(t, r.Screen().Filter(tea.MouseMotionMsg(inCell)), "a motion within the last cell reaches nothing")

		inCell.Y += cellHeight
		assert.Equal(t, tea.MouseMotionMsg{X: col, Y: row + 1, Button: tea.MouseNone, Mod: 0},
			r.Screen().Filter(tea.MouseMotionMsg(inCell)), "a motion into the next cell reaches the TUI in cells")

		assert.Contains(t, r.Screen().Farewell(), ansi.ResetModeMouseExtSgrPixel)

		r.Screen().Reattach()
		assert.Empty(t, r.Screen().Farewell(), "another terminal starts in cells")
	})
}

// TestPixelReportsResume covers a TUI that gets its terminal back, such as after a passphrase prompt,
// where the terminal reports the pointer in cells until gofi turns pixel reports on again. A click
// selects its row both before and after that. One that arrives before the terminal answers can be in cells
// or in pixels, and selects nothing. An answer from before that says pixel reports are on changes none of it.
func TestPixelReportsResume(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		pixelsOn(t, r)

		asked := r.Send(tea.ResumeMsg{})
		assert.Contains(t, asked, ansi.ResetModeMouseExtSgrPixel+ansi.SetModeMouseExtSgr, "gofi starts over in cells")
		assert.Contains(t, r.Screen().Farewell(), ansi.ResetModeMouseExtSgrPixel,
			"a quit before the switch to cells is written still turns pixel reports off")
		assert.Contains(t, asked, ansi.RequestModeMouseExtSgrPixel)

		r.Click(r.Cell("Moon Safari"))
		assert.False(t, selected(t, r.Rig, "Moon Safari"), "a click before the answer")

		r.Send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeSet})
		r.Click(r.Cell("Moon Safari"))
		assert.False(t, selected(t, r.Rig, "Moon Safari"), "a click after an old answer")

		wait := r.Update(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeReset})

		r.Click(r.Cell("Moon Safari"))
		assert.True(t, selected(t, r.Rig, "Moon Safari"), "a click in cells")

		require.Contains(t, r.Run(wait), ansi.SetModeMouseExtSgrPixel, "gofi turns pixel reports on again")
		r.Send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeSet})

		col, row := r.Cell("Mezzanine")
		r.Send(tea.MouseClickMsg(at(col, row, 10)))
		assert.True(t, selected(t, r.Rig, "Mezzanine"), "a click in pixels")
	})
}

// TestPixelReportsResumeLate covers a terminal handed over before its first answer, which arrives after
// the TUI got the terminal back, on a connection so slow that the answer to the new question comes after
// the TUI's wait. The TUI stays in cells until the terminal says pixel reports are on.
func TestPixelReportsResumeLate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		require.Contains(t, r.Run(r.Screen().Init()), ansi.RequestModeMouseExtSgrPixel, "the TUI asks")
		r.Send(uv.CellSizeEvent{Width: cellWidth, Height: cellHeight})
		r.Send(tea.ResumeMsg{})

		late := r.Send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeReset})
		require.Contains(t, late, ansi.SetModeMouseExtSgrPixel, "the old answer starts the wait")
		r.Send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeReset})

		r.Click(r.Cell("Moon Safari"))
		assert.True(t, selected(t, r.Rig, "Moon Safari"), "a click in cells")

		r.Send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeSet})

		col, row := r.Cell("Mezzanine")
		r.Send(tea.MouseClickMsg(at(col, row, 10)))
		assert.True(t, selected(t, r.Rig, "Mezzanine"), "a click in pixels")
	})
}

// TestPixelReportsResumeStale covers a switch to pixel reports that waits to be written while the TUI gets its
// terminal back. The TUI is in cells again by then, so nothing is written.
func TestPixelReportsResumeStale(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		require.Contains(t, r.Run(r.Screen().Init()), ansi.RequestModeMouseExtSgrPixel, "the TUI asks")
		r.Send(uv.CellSizeEvent{Width: cellWidth, Height: cellHeight})

		wait := r.Update(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeReset})
		require.NotNil(t, wait)

		stale := r.Update(wait())
		require.NotNil(t, stale, "the switch waits to be written")

		r.Send(tea.ResumeMsg{})
		assert.Empty(t, r.Run(stale))
	})
}

// TestResumeEndsDrag covers a scrollbar held while the TUI hands its terminal over, whose release never
// comes. The pointer moves no window once the TUI has the terminal back.
func TestResumeEndsDrag(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)

		r.Send(tea.MouseClickMsg{X: barCol, Y: barTop, Button: tea.MouseLeft, Mod: 0})
		r.Send(tea.MouseMotionMsg{X: barCol, Y: barTop + 2, Button: tea.MouseLeft, Mod: 0})

		held := footer(t, r)
		require.NotEqual(t, "1–25 of 1,046", held, "the drag moves the window")

		r.Send(tea.ResumeMsg{})
		r.Send(tea.MouseMotionMsg{X: barCol, Y: barTop + 6, Button: tea.MouseNone, Mod: 0})
		assert.Equal(t, held, footer(t, r))
	})
}

// TestCellReports covers a terminal that does not know pixel reports. gofi never turns them on, a
// click stays in cells, and gofi has nothing to turn off as it leaves. A terminal that keeps them
// off when gofi turns them on also stays in cells.
func TestCellReports(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		r.Run(r.Screen().Init())
		r.Send(uv.CellSizeEvent{Width: cellWidth, Height: cellHeight})

		answer := r.Send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeNotRecognized})
		assert.NotContains(t, answer, ansi.SetModeMouseExtSgrPixel)
		assert.NotContains(t, r.Send(tea.ResumeMsg{}), ansi.RequestModeMouseExtSgrPixel, "gofi asks no second time")

		r.Click(r.Cell("Moon Safari"))
		assert.True(t, selected(t, r.Rig, "Moon Safari"))
		assert.NotContains(t, r.Screen().Farewell(), ansi.ResetModeMouseExtSgrPixel)

		kept := newMouseRig(t, 120, 36)
		kept.Run(kept.Screen().Init())
		kept.Send(uv.CellSizeEvent{Width: cellWidth, Height: cellHeight})
		kept.Send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeReset})
		kept.Send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeReset})

		kept.Click(kept.Cell("Moon Safari"))
		assert.True(t, selected(t, kept.Rig, "Moon Safari"), "the click stays in cells")
	})
}
