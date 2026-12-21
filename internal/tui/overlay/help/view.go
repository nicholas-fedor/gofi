// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package help

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// CloseZone covers the window while the help overlay shows, so that any click closes the overlay.
type CloseZone struct{}

// overlay is the help overlay's box, drawn as [box.DrawFitted] fits a dialog to its area, with the
// arrangement it drew last, which lists its blank rows.
type overlay struct {
	// groups are the groups of keys the overlay lists.
	groups []keymap.Group
	// placed is where the parts of the overlay went when it was last drawn.
	placed arrangement
}

// The help overlay's box fits its area as the dialogs do.
var (
	_ box.Drawer     = (*overlay)(nil)
	_ box.GapLister  = (*overlay)(nil)
	_ box.OverDrawer = (*overlay)(nil)
)

// Draw dims everything on the canvas and draws the help overlay over it, centered in area.
//
// The groups fill as many columns as fit the area's width. They are spaced as on the 120x36 board
// when there is room and packed closer when there is not. When even that is too wide, they stack in
// fewer columns.
//
// The footer wraps between the parts of its mouse line.
//
// An area too short for every row leaves out the overlay's blank rows first, then the footer's
// lines, then its lowest keys. Once the close hint's line is left out, the hint shows at the right
// of the bottom border, where a panel shows its footer.
//
// Parameters:
//   - cv: the canvas to draw on, holding the screen under the overlay.
//   - area: where to center the overlay, such as the window above the player.
//   - groups: the groups of keys, from the left.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, area *layout.Rect, groups []keymap.Group, pal *style.Palette) {
	cv.Restyle(pal.Dimmer())

	box.DrawFitted(cv, area, &overlay{groups: groups, placed: arrangement{}}, pal)
}

// Draw draws the overlay's box centered in area, as [Draw] describes it, and marks it as a dialog's
// box.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where to center the overlay.
//   - pal: the styles to draw with.
func (h *overlay) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	h.placed = fit(area, h.groups)

	placed := &h.placed
	frame := &placed.box

	if frame.Width <= insetLeft+insetRight || frame.Height <= style.BorderCells {
		return
	}

	edge, fill := pal.Style(theme.BorderFocus, theme.Surface, false), pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, frame, edge, fill)
	cv.Mark(frame.Col, frame.Row, frame.Width, frame.Height, box.Zone{})

	// The title keeps the corner and one rule cell clear on either side.
	titleWidth := frame.Width - layout.Margin - layout.Margin
	title := canvas.Fit(" "+overlayTitle+" ", titleWidth)
	cv.Text(frame.Col+layout.Margin, frame.Row, title, pal.Style(theme.Accent, theme.Surface, true), titleWidth)

	footerTop := frame.Row + frame.Height - 1 - len(placed.footer)
	bodyTop := frame.Row + 1 + topRows
	col := frame.Col + insetLeft
	right := frame.Col + frame.Width - insetRight

	// Columns past the right of a box cut to its area are left out.
	for i := 0; i < len(placed.columns) && col < right; i++ {
		column := &placed.columns[i]
		place := layout.Rect{
			Col: col, Row: bodyTop, Width: min(column.width, right-col), Height: footerTop - 1 - bodyTop,
		}

		drawColumn(cv, column, &place, pal)

		col += column.width + placed.gap
	}

	drawFooter(cv, placed, footerTop, pal)
}

// DrawOver draws the close hint at the right of the bottom border when the box as it shows has left
// out the footer's last line.
//
// The hint keeps a rule cell and the corner clear on either side, and a box too narrow for that
// leaves it out.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - shown: the overlay's box as it shows, borders included.
//   - pal: the styles to draw with.
func (h *overlay) DrawOver(cv *canvas.Canvas, _, shown *layout.Rect, pal *style.Palette) {
	height := h.placed.box.Height
	bottom := height - 1
	hint := " " + closeHint + " "
	width := canvas.Width(hint)

	kept := box.KeptRows(height, shown.Height, h.Gaps())
	fits := width <= shown.Width-layout.Margin-layout.Margin

	// The footer's last line is the row above the bottom border.
	if shown.Height < style.BorderCells || !fits || slices.Contains(kept, bottom-1) {
		return
	}

	right := shown.Col + shown.Width - layout.Margin

	cv.Text(right-width, shown.Row+shown.Height-1, hint, pal.Style(theme.TextDim, theme.Surface, false), width)
}

// Gaps returns the overlay's blank rows, counted from its top border, in the order a short area
// leaves them out. First is the one above the footer, then the one below the top border, and then
// the one below the group headings.
//
// Returns:
//   - []int: the rows, of the layout last drawn.
func (h *overlay) Gaps() []int {
	footerTop := h.placed.box.Height - 1 - len(h.placed.footer)

	return []int{footerTop - 1, topRows, topRows + headRows}
}

// drawColumn draws the groups of one column, cut to the column's area. Each heading comes before
// its keys and what they do.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - column: the column.
//   - area: where the column goes.
//   - pal: the styles to draw with.
func drawColumn(cv *canvas.Canvas, column *keyColumn, area *layout.Rect, pal *style.Palette) {
	heading := pal.Style(theme.TextDim, theme.Surface, true)
	keys := pal.Style(theme.Accent, theme.Surface, true)
	texts := pal.Style(theme.TextMuted, theme.Surface, false)
	keyWidth := min(column.keys, area.Width)
	textWidth := max(area.Width-column.keys, 0)
	end := area.Row + area.Height
	row := area.Row

	for i := range column.groups {
		group := &column.groups[i]
		if i > 0 {
			row += groupGap
		}

		if row < end {
			cv.Text(area.Col, row, canvas.Fit(group.Title, area.Width), heading, area.Width)
		}

		row += headRows

		for j := 0; j < len(group.Entries) && row < end; j++ {
			entry := &group.Entries[j]

			cv.Text(area.Col, row, canvas.Fit(entry.Caps, keyWidth), keys, keyWidth)
			cv.Text(area.Col+column.keys, row, canvas.Fit(entry.Text, textWidth), texts, textWidth)

			row++
		}
	}
}

// drawFooter draws the mouse line from row top down, and the close hint at the right of its last
// line.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - placed: the overlay's arrangement, with its box and footer lines.
//   - top: the row of the first footer line.
//   - pal: the styles to draw with.
func drawFooter(cv *canvas.Canvas, placed *arrangement, top int, pal *style.Palette) {
	paint := pal.Style(theme.TextDim, theme.Surface, false)
	col := placed.box.Col + insetLeft
	width := placed.box.Width - insetLeft - insetRight

	for i, line := range placed.footer {
		// A box too short for the whole footer keeps its top border.
		if top+i > placed.box.Row {
			cv.Text(col, top+i, canvas.Fit(line, width), paint, width)
		}
	}

	closeCol := max(col+width-canvas.Width(closeHint), col)
	cv.Text(closeCol, top+len(placed.footer)-1, closeHint, paint, width)
}
