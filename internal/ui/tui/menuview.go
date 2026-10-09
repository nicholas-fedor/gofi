// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// statusLook is how a source's status shows beside its name.
type statusLook struct {
	// mark is the glyph before the name.
	mark string
	// word replaces the count after the name, or is "" when the count shows.
	word string
	// tone colors the mark and the word.
	tone theme.Token
}

// menuRow is one entry of the menu as it is drawn: its texts and their styles.
type menuRow struct {
	// mark is the status mark.
	mark string
	// name is the display name of the source.
	name string
	// label is the count or status word after the name, or "".
	label string
	// markStyle is the style of the mark.
	markStyle canvas.Style
	// nameStyle is the style of the name.
	nameStyle canvas.Style
	// labelStyle is the style of the label.
	labelStyle canvas.Style
}

// Source menu layout, from the source menu boards.
const (
	// menuNameInset is how far the source names start from the menu's left border: the border, a
	// space, the status mark and a space. The names line up under the source picker.
	menuNameInset = 4
	// menuChrome is how many cells of a menu row hold neither the name nor its label: the two
	// borders, the status mark, the spaces on either side of it and the space after the label.
	menuChrome = 6
	// menuLabelGap is the least space between a source's name and its label.
	menuLabelGap = 2
	// menuLabelInset is how far the labels end from the menu's right border: one space.
	menuLabelInset = 2
)

// Status marks and words, from the source menu and sidebar boards.
const (
	// glyphStatus marks a source that is connected or not checked yet.
	glyphStatus = "●"
	// glyphSignIn marks a server that needs signing in again.
	glyphSignIn = "▲"
	// signInCopy replaces the count of a server that needs signing in again.
	signInCopy = "sign in"
	// offlineCopy replaces the count of a server that could not be reached.
	offlineCopy = "offline"
)

// drawSourceMenu draws the open source menu over the top of a panel, under its source picker.
// The menu hides the cells under it. Its names line up under the picker text, and it moves left
// when the panel is too narrow for that. A panel too short for every source shows the ones
// around the cursor.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the panel the menu hangs in, including its border.
//   - picker: the column of the source picker in the panel's top border.
//   - menu: the menu, with its entries and cursor.
//   - pal: the styles to draw with.
func drawSourceMenu(cv *canvas.Canvas, panel *rect, picker int, menu *sourceMenu, pal *palette) {
	rows := min(len(menu.entries), panel.height-2*borderCells)
	if rows <= 0 {
		return
	}

	content := min(menuContent(menu.entries), panel.width-borderCells-menuChrome)
	width := content + menuChrome
	col := max(min(picker-menuNameInset, panel.col+panel.width-1-width), panel.col+1)
	box := rect{col: col, row: panel.row + 1, width: width, height: rows + borderCells}

	edge, fill := pal.style(theme.BorderFocus, theme.Surface, false), pal.style(theme.Text, theme.Surface, false)
	drawMenuBox(cv, &box, edge, fill)

	first := min(scrolled(0, menu.cursor, rows), len(menu.entries)-rows)
	for i := range rows {
		index, line := first+i, box.row+1+i
		shown := menuRowOf(&menu.entries[index], pal)

		if index == menu.cursor {
			shown.highlight(pal)
			cv.Fill(box.col+1, line, box.width-borderCells, 1, pal.style(theme.SelectionFg, theme.SelectionBg, false))
		}

		drawMenuRow(cv, &box, line, &shown)
	}
}

// highlight turns the row into the one the cursor shows: every text in the selection colors,
// with the name in bold.
//
// Parameters:
//   - pal: the styles to draw with.
func (r *menuRow) highlight(pal *palette) {
	plain := pal.style(theme.SelectionFg, theme.SelectionBg, false)

	r.markStyle, r.nameStyle, r.labelStyle = plain, pal.style(theme.SelectionFg, theme.SelectionBg, true), plain
}

// drawMenuRow draws one source on its row of the menu: the status mark, the name, and the count
// or status word at the right. A name too long for the row is cut short.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the menu, including its border.
//   - line: the canvas row of the entry.
//   - shown: the entry's texts and styles.
func drawMenuRow(cv *canvas.Canvas, box *rect, line int, shown *menuRow) {
	nameCol := box.col + menuNameInset
	labelCol := box.col + box.width - menuLabelInset - canvas.Width(shown.label)
	nameWidth := box.col + box.width - menuLabelInset - nameCol

	if shown.label != "" {
		nameWidth = labelCol - menuLabelGap - nameCol
	}

	cv.Text(nameCol-margin, line, shown.mark, shown.markStyle, 1)
	cv.Text(nameCol, line, canvas.Fit(shown.name, nameWidth), shown.nameStyle, nameWidth)
	cv.Text(labelCol, line, shown.label, shown.labelStyle, -1)
}

// drawMenuBox draws the rounded box of the menu, filled with one style.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: where the box goes, including its border.
//   - edge: the style of the border.
//   - fill: the style of the cells inside.
func drawMenuBox(cv *canvas.Canvas, box *rect, edge, fill canvas.Style) {
	right, bottom := box.col+box.width-1, box.row+box.height-1

	cv.Fill(box.col, box.row, box.width, box.height, fill)
	drawRule(cv, box.col, box.row, box.width, edge)
	drawRule(cv, box.col, bottom, box.width, edge)

	for row := box.row + 1; row < bottom; row++ {
		cv.Text(box.col, row, edgeVertical, edge, 1)
		cv.Text(right, row, edgeVertical, edge, 1)
	}

	cv.Text(box.col, box.row, cornerTopLeft, edge, 1)
	cv.Text(right, box.row, cornerTopRight, edge, 1)
	cv.Text(box.col, bottom, cornerBottomLeft, edge, 1)
	cv.Text(right, bottom, cornerBottomRight, edge, 1)
}

// menuContent returns how many cells the widest entry needs for its name and label.
//
// Parameters:
//   - entries: the entries of the menu.
//
// Returns:
//   - int: the width of the widest name, plus the gap and the label when it has one.
func menuContent(entries []menuEntry) int {
	widest := 0

	for i := range entries {
		look := lookOf(entries[i].status)
		label, _ := menuLabel(&entries[i], &look)

		width := canvas.Width(entries[i].name)
		if label != "" {
			width += menuLabelGap + canvas.Width(label)
		}

		widest = max(widest, width)
	}

	return widest
}

// menuRowOf returns how an entry shows away from the cursor, on the menu's surface.
//
// Parameters:
//   - entry: the source.
//   - pal: the styles to draw with.
//
// Returns:
//   - menuRow: the entry's texts and styles.
func menuRowOf(entry *menuEntry, pal *palette) menuRow {
	look := lookOf(entry.status)
	label, labelTone := menuLabel(entry, &look)

	return menuRow{
		mark:       look.mark,
		name:       entry.name,
		label:      label,
		markStyle:  pal.style(look.tone, theme.Surface, false),
		nameStyle:  pal.style(theme.Text, theme.Surface, false),
		labelStyle: pal.style(labelTone, theme.Surface, false),
	}
}

// menuLabel returns what follows a source's name in the menu: the status word of a server that
// needs attention, or else the count once it is known.
//
// Parameters:
//   - entry: the source.
//   - look: how the source's status shows.
//
// Returns:
//   - string: the label, or "" when there is nothing to say.
//   - theme.Token: the label's color.
func menuLabel(entry *menuEntry, look *statusLook) (string, theme.Token) {
	switch {
	case look.word != "":
		return look.word, look.tone
	case entry.counted:
		return thousands(entry.count), theme.TextDim
	default:
		return "", theme.TextDim
	}
}

// lookOf returns how a status shows: a dot in the success color when connected, a dim dot when
// not checked yet, a triangle and sign in in the warning color, and a cross and offline in the
// error color.
//
// Parameters:
//   - status: the status.
//
// Returns:
//   - statusLook: the mark, the word and their color.
func lookOf(status Status) statusLook {
	switch status {
	case StatusConnected:
		return statusLook{mark: glyphStatus, word: "", tone: theme.Success}
	case StatusSignIn:
		return statusLook{mark: glyphSignIn, word: signInCopy, tone: theme.Warning}
	case StatusOffline:
		return statusLook{mark: glyphFailed, word: offlineCopy, tone: theme.Error}
	default:
		// A server not checked yet gets the dim dot.
		return statusLook{mark: glyphStatus, word: "", tone: theme.TextDim}
	}
}
