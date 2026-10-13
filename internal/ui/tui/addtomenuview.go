// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// cursorZone marks where the row under the cursor shows its title, so a menu that acts on the row,
// such as the Add to playlist menu, hangs under it. A click on it does nothing, since the row's
// own zone, marked after it, takes the click.
type cursorZone struct{}

// Add to playlist menu layout, from the album detail board.
const (
	// addToInset is how far the menu's rows start from its left border: the border and a space,
	// so they start at the title of the row the menu hangs under.
	addToInset = 2
	// addToTitleChrome is how many cells of the top border hold no title: the corners, the dash
	// and the space on either side of it.
	addToTitleChrome = 6
	// addToRowChrome is how many cells of a row hold no name: the borders and a space on either
	// side of it.
	addToRowChrome = 4
	// addToFixedRows is how many rows the menu takes beside its playlists: the borders, the rule
	// and the row that creates a playlist.
	addToFixedRows = 4
)

// markCursor marks where the row under the cursor shows its title, for drawAddToMenu.
//
// Parameters:
//   - cv: the canvas to mark.
//   - col: the title's column.
//   - row: the row's canvas row.
func markCursor(cv *canvas.Canvas, col, row int) {
	cv.Mark(col, row, 1, 1, cursorZone{})
}

// drawAddToMenu draws the open Add to playlist menu under the row under the cursor, its rows
// from the row's title, or over the row when the panel holds no room under it: the playlists, a
// rule, and the row that creates a playlist, in text-dim. The menu hides the cells under it, and
// the cursor's row shows in the selection colors. A click on a row chooses it, and the wheel
// moves the cursor.
//
// Parameters:
//   - cv: the canvas to draw on, which the open view has drawn and marked.
//   - panel: the main panel, including its border.
//   - menu: the menu.
//   - pal: the styles to draw with.
func drawAddToMenu(cv *canvas.Canvas, panel *rect, menu *addToMenu, pal *palette) {
	anchor, ok := cursorAnchor(cv, panel)
	if !ok {
		return
	}

	shown := min(len(menu.names), panel.height-borderCells-addToFixedRows)
	if shown < 0 {
		return
	}

	content := canvas.Width(addToTitle) + addToTitleChrome - addToRowChrome
	for _, name := range append([]string{newPlaylistCopy}, menu.names...) {
		content = max(content, canvas.Width(name))
	}

	width := min(content+addToRowChrome, panel.width-borderCells)
	height := shown + addToFixedRows

	box := rect{
		col: max(min(anchor.col-addToInset, panel.col+panel.width-1-width), panel.col+1), row: anchor.row + 1,
		width: width, height: height,
	}

	if box.row+box.height > panel.row+panel.height-1 {
		box.row = max(anchor.row-box.height, panel.row+1)
	}

	edge, fill := pal.style(theme.BorderFocus, theme.Surface, false), pal.style(theme.Text, theme.Surface, false)
	drawRoundBox(cv, &box, edge, fill)
	cv.Mark(box.col, box.row, box.width, box.height, menuBoxZone{})

	title := canvas.Fit(addToTitle, max(box.width-addToTitleChrome, 0))
	cv.Text(box.col+margin, box.row, " "+title+" ", pal.style(theme.Accent, theme.Surface, true), -1)
	cv.Text(box.col+margin, box.row, " ", fill, 1)
	cv.Text(box.col+margin+1+canvas.Width(title), box.row, " ", fill, 1)

	first := scrolled(0, min(menu.cursor, len(menu.names)-1), shown, len(menu.names))
	for i := range shown {
		drawAddToRow(cv, &box, box.row+1+i, first+i, menu, pal)
	}

	rule := box.row + 1 + shown
	cv.Text(box.col+1, rule, strings.Repeat(glyphRule, box.width-borderCells),
		pal.style(theme.Border, theme.Surface, false), -1)
	drawAddToRow(cv, &box, rule+1, len(menu.names), menu, pal)
}

// drawAddToRow draws one row of the Add to playlist menu: a playlist's name, or the row that
// creates one in text-dim, in the selection colors under the cursor.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the menu, including its border.
//   - line: the row's canvas row.
//   - index: the row's place among the playlists, len(menu.names) for the row that creates one.
//   - menu: the menu.
//   - pal: the styles to draw with.
func drawAddToRow(cv *canvas.Canvas, box *rect, line, index int, menu *addToMenu, pal *palette) {
	name, tone := newPlaylistCopy, theme.TextDim
	if index < len(menu.names) {
		name, tone = menu.names[index], theme.Text
	}

	shown := menuRow{
		mark: "", name: name, label: "", markStyle: pal.style(tone, theme.Surface, false),
		nameStyle: pal.style(tone, theme.Surface, false), labelStyle: pal.style(tone, theme.Surface, false),
	}

	if index == menu.cursor {
		shown.highlight(pal)
		cv.Fill(box.col+1, line, box.width-borderCells, 1, pal.style(theme.SelectionFg, theme.SelectionBg, false))
	}

	drawMenuRow(cv, box, line, &shown, addToInset)
	cv.Mark(box.col+1, line, box.width-borderCells, 1, menuItemZone{index: index})
}

// cursorAnchor returns where the row under the cursor shows its title, as the open view marked
// it, or the panel's first row inside it when the view marked none, such as the Now playing view.
//
// Parameters:
//   - cv: the canvas the view drew on.
//   - panel: the main panel, including its border.
//
// Returns:
//   - rect: the title's cell.
//   - bool: whether the panel holds room for a menu.
func cursorAnchor(cv *canvas.Canvas, panel *rect) (rect, bool) {
	if panel.width <= borderCells+addToRowChrome || panel.height <= borderCells+addToFixedRows {
		return rect{col: 0, row: 0, width: 0, height: 0}, false
	}

	zones := cv.Zones()
	for _, zone := range slices.Backward(zones) {
		if _, ok := zone.Tag.(cursorZone); ok {
			return rect{col: zone.Col, row: zone.Row, width: 1, height: 1}, true
		}
	}

	return rect{col: panel.col + 1 + addToInset, row: panel.row, width: 1, height: 1}, true
}
