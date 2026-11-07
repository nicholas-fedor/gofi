// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Tab is a view of the tab strip.
type Tab struct {
	// Title names the view, such as Albums.
	Title string
	// Number is the view's number, the key that opens it.
	Number int
}

// TabZone opens a view: a row of the sidebar, the SOURCES header, or a tab of the tab strip.
type TabZone struct {
	// Number is the view's number, the key that opens it.
	Number int
}

// tabsCol is the first column of the tab strip.
const tabsCol = 2

// drawTabs draws the tab strip on a row, each tab as " N Name " with no cells between them, so
// the seven tabs fit in 80 columns. The open tab shows in the selection colors. A click on a tab
// opens its view.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the row to draw on.
//   - tabs: the tabs, in strip order.
//   - open: the number of the open tab, or 0 while none is highlighted.
//   - pal: the styles to draw with.
func drawTabs(cv *canvas.Canvas, row int, tabs []Tab, open int, pal *style.Palette) {
	cv.Fill(0, row, cv.Width(), 1, pal.Style(theme.Text, theme.Surface, false))

	col := tabsCol

	for _, each := range tabs {
		numberStyle := pal.Style(theme.TextDim, theme.Surface, false)
		nameStyle := pal.Style(theme.Text, theme.Surface, false)

		if each.Number == open {
			numberStyle = pal.Style(theme.SelectionFg, theme.SelectionBg, false)
			nameStyle = pal.Style(theme.SelectionFg, theme.SelectionBg, true)
		}

		start := col

		col += cv.Text(col, row, " "+strconv.Itoa(each.Number)+" ", numberStyle, -1)
		col += cv.Text(col, row, each.Title+" ", nameStyle, -1)

		cv.Mark(start, row, col-start, 1, TabZone{Number: each.Number})
	}
}
