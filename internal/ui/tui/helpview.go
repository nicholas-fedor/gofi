// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// helpBox is the help overlay's box, drawn as [dialog.DrawFitted] fits a dialog to its area. It keeps the
// layout it drew last, which names its blank rows.
type helpBox struct {
	// groups are the groups of keys the overlay lists.
	groups []helpGroup
	// layout is where the parts of the overlay went when it was last drawn.
	layout helpLayout
}

// The help overlay's box fits its area as the dialogs do.
var (
	_ dialog.Drawer    = (*helpBox)(nil)
	_ dialog.GapLister = (*helpBox)(nil)
)

// drawHelp dims everything on the canvas and draws the help overlay over it, centered in area.
// The groups fill as many columns as fit the area's width: spaced as on the 120x36 board when
// there is room, packed closer when there is not, and stacked in fewer columns when even that is
// too wide. The footer wraps between the parts of its mouse line. An area too short for every row
// leaves out the overlay's blank rows first, then its lowest keys, and keeps the footer.
//
// Parameters:
//   - cv: the canvas to draw on, holding the screen under the overlay.
//   - area: where to center the overlay, such as the window above the player.
//   - groups: the groups of keys, from the left.
//   - pal: the styles to draw with.
func drawHelp(cv *canvas.Canvas, area *layout.Rect, groups []helpGroup, pal *style.Palette) {
	cv.Restyle(dimmer(pal))

	dialog.DrawFitted(cv, area, &helpBox{groups: groups, layout: helpLayout{}}, pal)
}

// Draw draws the overlay's box, centered in area, as drawHelp describes it, and marks it as a
// dialog's box.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where to center the overlay.
//   - pal: the styles to draw with.
func (h *helpBox) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	h.layout = layoutHelp(area, h.groups)

	geometry := &h.layout
	box := &geometry.box

	if box.Width <= helpInsetLeft+helpInsetRight || box.Height <= style.BorderCells {
		return
	}

	edge, fill := pal.Style(theme.BorderFocus, theme.Surface, false), pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, box, edge, fill)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, dialog.BoxZone{})

	// The title keeps the corner and one rule cell clear on either side.
	titleWidth := box.Width - layout.Margin - layout.Margin
	title := canvas.Fit(" "+helpTitle+" ", titleWidth)
	cv.Text(box.Col+layout.Margin, box.Row, title, pal.Style(theme.Accent, theme.Surface, true), titleWidth)

	footerTop := box.Row + box.Height - 1 - len(geometry.footer)
	bodyTop := box.Row + 1 + helpTopRows
	col := box.Col + helpInsetLeft
	right := box.Col + box.Width - helpInsetRight

	// Columns past the right of a box cut to its area are left out.
	for i := 0; i < len(geometry.columns) && col < right; i++ {
		column := &geometry.columns[i]
		place := layout.Rect{
			Col: col, Row: bodyTop, Width: min(column.width, right-col), Height: footerTop - 1 - bodyTop,
		}

		drawHelpColumn(cv, column, &place, pal)

		col += column.width + geometry.gap
	}

	drawHelpFooter(cv, geometry, footerTop, pal)
}

// Gaps returns the overlay's blank rows, counted from its top border, in the order a short area
// leaves them out: the one above the footer, the one below the top border, and the one below the
// group headings.
//
// Returns:
//   - []int: the rows, of the layout last drawn.
func (h *helpBox) Gaps() []int {
	footerTop := h.layout.box.Height - 1 - len(h.layout.footer)

	return []int{footerTop - 1, helpTopRows, helpTopRows + helpHeadRows}
}

// drawHelpColumn draws the groups of one column: each heading, then its keys and what they do,
// cut to the column's area.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - column: the column.
//   - area: where the column goes.
//   - pal: the styles to draw with.
func drawHelpColumn(cv *canvas.Canvas, column *helpColumn, area *layout.Rect, pal *style.Palette) {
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
			row += helpGroupGap
		}

		if row < end {
			cv.Text(area.Col, row, canvas.Fit(group.title, area.Width), heading, area.Width)
		}

		row += helpHeadRows

		for j := 0; j < len(group.entries) && row < end; j++ {
			entry := &group.entries[j]

			cv.Text(area.Col, row, canvas.Fit(entry.caps, keyWidth), keys, keyWidth)
			cv.Text(area.Col+column.keys, row, canvas.Fit(entry.text, textWidth), texts, textWidth)

			row++
		}
	}
}

// drawHelpFooter draws the mouse line from row top down, and the close hint at the right of its
// last line.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - geometry: the overlay's layout, with its box and footer lines.
//   - top: the row of the first footer line.
//   - pal: the styles to draw with.
func drawHelpFooter(cv *canvas.Canvas, geometry *helpLayout, top int, pal *style.Palette) {
	paint := pal.Style(theme.TextDim, theme.Surface, false)
	col := geometry.box.Col + helpInsetLeft
	width := geometry.box.Width - helpInsetLeft - helpInsetRight

	for i, line := range geometry.footer {
		// A box too short for the whole footer keeps its top border.
		if top+i > geometry.box.Row {
			cv.Text(col, top+i, canvas.Fit(line, width), paint, width)
		}
	}

	closeCol := max(col+width-canvas.Width(helpClose), col)
	cv.Text(closeCol, top+len(geometry.footer)-1, helpClose, paint, width)
}

// dimmer returns the restyle that dims the screen behind the help overlay, as the help overlay
// board shows it. Text in any theme color turns to the dim color, and the highlighted
// backgrounds of the cursor row and accent controls turn to surface-alt. The plain backgrounds
// keep their colors, and so do colors from outside the theme, such as cover art. A theme color
// can be nil, the terminal's default, so text in the Terminal theme's default foreground dims
// too. Under a theme without a default color, a nil foreground stays as it is. The art
// placeholder and the note drawn on it keep their background, even under a theme whose art
// placeholder shares the cursor row's color, as the Terminal theme's bright black does.
//
// Parameters:
//   - pal: the styles of the theme.
//
// Returns:
//   - func(canvas.Style) canvas.Style: the dimmed style of a cell, given its style.
func dimmer(pal *style.Palette) func(canvas.Style) canvas.Style {
	th := pal.Theme
	tokens := theme.Tokens()
	themed := make(map[color.Color]bool, len(tokens))

	for _, tok := range tokens {
		themed[th.Color(tok)] = true
	}

	lit := map[color.Color]bool{th.Color(theme.SelectionBg): true, th.Color(theme.Accent): true}
	dim, alt, art := th.Color(theme.TextDim), th.Color(theme.SurfaceAlt), th.Color(theme.ArtPlaceholder)

	return func(paint canvas.Style) canvas.Style {
		// The art placeholder has no text, and only the dim note glyph is drawn on it.
		placeholder := paint.BG == art && (paint.FG == nil || paint.FG == dim)

		if themed[paint.FG] {
			paint.FG = dim
		}

		if paint.BG != nil && lit[paint.BG] && !placeholder {
			paint.BG = alt
		}

		return paint
	}
}
