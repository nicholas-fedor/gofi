// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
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

// menuRow is one entry of a menu as it is drawn: its texts and their styles.
type menuRow struct {
	// mark is the status mark before the name, or "" in a menu without marks.
	mark string
	// name is the entry's name, such as the display name of a source.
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

// menuLayout is a menu as drawMenu draws it: its rows, the cursor, and where the names go.
type menuLayout struct {
	// rows are the entries, in order.
	rows []menuRow
	// cursor is the position of the highlighted entry.
	cursor int
	// inset is how far the names start from the menu's left border, so they start at the column
	// the menu hangs from, such as under the sort picker's text.
	inset int
	// chrome is how many cells of a row hold neither the name nor its label.
	chrome int
	// end is the column of the menu's right border for a menu that ends under the last cell of
	// the button it hangs from, such as the add source menu, or 0 for a menu whose names line up
	// under its picker.
	end int
	// labelCells is the least room a row's label takes, or 0 for a label as wide as its text.
	labelCells int
	// rule is the row a rule shows above, such as the sort menu's Favorites only, or 0 for a menu
	// with no rule.
	rule int
}

// Menu layout, from the source menu and sort menu boards.
const (
	// menuNameInset is how far the source names start from the menu's left border: the border, a
	// space, the status mark and a space. The names start where sourcePickerCol says, from the
	// source picker's arrow.
	menuNameInset = 4
	// menuChrome is how many cells of a source menu row hold neither the name nor its label: the
	// two borders, the status mark, the spaces on either side of it and the space after the label.
	menuChrome = 6
	// menuCountCells is the least room a source menu's label takes: a count of five characters,
	// such as 1,046, so a menu of short counts keeps the width the source menu boards give it.
	menuCountCells = 5
	// sortNameInset is how far the order names start from the sort menu's left border: the border
	// and a space. The names line up under the sort picker.
	sortNameInset = 2
	// sortChrome is how many cells of a sort menu row hold no name: the two borders and a space on
	// either side of the name.
	sortChrome = 4
	// menuLabelGap is the least space between a source's name and its label.
	menuLabelGap = 2
	// menuLabelInset is how far the labels end from the menu's right border: one space.
	menuLabelInset = 2
)

// Status marks and words, from the source menu and sidebar boards.
const (
	// signInCopy replaces the count of a server that needs signing in again.
	signInCopy = "sign in"
	// offlineCopy replaces the count of a server that could not be reached.
	offlineCopy = "offline"
)

// drawSourceMenu draws the open source menu over the top of a panel, under its source picker,
// as drawMenu places it, with each source's status mark and its count or status word.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the panel the menu hangs in, including its border.
//   - picker: the column of the source picker in the panel's top border.
//   - menu: the menu, with its entries and cursor.
//   - pal: the styles to draw with.
func drawSourceMenu(cv *canvas.Canvas, panel *layout.Rect, picker int, menu *sourceMenu, pal *style.Palette) {
	rows := make([]menuRow, 0, len(menu.entries))
	for i := range menu.entries {
		rows = append(rows, menuRowOf(&menu.entries[i], pal))
	}

	geometry := menuLayout{
		rows: rows, cursor: menu.cursor, inset: menuNameInset, chrome: menuChrome, end: 0, labelCells: menuCountCells,
		rule: 0,
	}

	drawMenu(cv, panel, picker, &geometry, pal)
}

// drawSortMenu draws the open sort menu over the top of a panel, under its sort picker, as
// drawMenu places it. It names each order the listing offers, with no mark and no label, and
// Favorites only below a rule while gofi keeps favorites.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the panel the menu hangs in, including its border.
//   - picker: the column of the sort picker in the panel's top border.
//   - names: the menu's entries, in order, Favorites only last when the menu offers it.
//   - menu: the menu, with its cursor.
//   - pal: the styles to draw with.
func drawSortMenu(
	cv *canvas.Canvas, panel *layout.Rect, picker int, names []string, menu *sortMenu, pal *style.Palette,
) {
	plain := pal.Style(theme.Text, theme.Surface, false)
	rows := make([]menuRow, 0, len(names))

	for _, name := range names {
		rows = append(rows, menuRow{
			mark: "", name: name, label: "", markStyle: plain, nameStyle: plain, labelStyle: plain,
		})
	}

	rule := 0
	if len(names) > 1 && names[len(names)-1] == favoritesOnlyCopy {
		rule = len(names) - 1
	}

	geometry := menuLayout{
		rows: rows, cursor: menu.cursor, inset: sortNameInset, chrome: sortChrome, end: 0, labelCells: 0, rule: rule,
	}

	drawMenu(cv, panel, picker, &geometry, pal)
}

// drawMenu draws an open menu over the top of a panel, on the row under its top border, with a
// rule above the layout's rule row when it has one. The menu hides the cells under it. Its names
// start at the picker's column, or its right border sits on the layout's end column, and it moves
// left when the panel is too narrow for that. A panel too short for every entry shows the ones
// around the cursor, and the cursor's entry shows in the selection colors. A click on an entry
// chooses it, and the wheel moves the cursor.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the panel the menu hangs in, including its border.
//   - picker: the column of the picker's text in the panel's top border.
//   - geometry: the menu's rows, its cursor and where its names go.
//   - pal: the styles to draw with.
func drawMenu(cv *canvas.Canvas, panel *layout.Rect, picker int, geometry *menuLayout, pal *style.Palette) {
	ruled := 0
	if geometry.rule > 0 {
		ruled = 1
	}

	rows := min(len(geometry.rows), panel.Height-2*style.BorderCells-ruled)
	if rows <= 0 {
		return
	}

	content := min(menuContent(geometry.rows, geometry.labelCells), panel.Width-style.BorderCells-geometry.chrome)
	width := content + geometry.chrome
	col := max(min(picker-geometry.inset, panel.Col+panel.Width-1-width), panel.Col+1)

	if geometry.end > 0 {
		col = max(min(geometry.end+1, panel.Col+panel.Width-1)-width, panel.Col+1)
	}

	box := layout.Rect{Col: col, Row: panel.Row + 1, Width: width, Height: rows + ruled + style.BorderCells}

	edge, fill := pal.Style(theme.BorderFocus, theme.Surface, false), pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, &box, edge, fill)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, menuBoxZone{})

	first := paging.Scrolled(0, geometry.cursor, rows, len(geometry.rows))
	for i := range rows {
		drawMenuEntry(cv, &box, geometry, first, first+i, pal)
	}
}

// drawMenuEntry draws one entry of an open menu on its row, below the rule when the menu has one
// that shows above it, in the selection colors under the cursor, and marks it for clicks.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the menu, including its border.
//   - geometry: the menu's rows, its cursor and its rule.
//   - first: the first entry that shows.
//   - index: the entry.
//   - pal: the styles to draw with.
func drawMenuEntry(cv *canvas.Canvas, box *layout.Rect, geometry *menuLayout, first, index int, pal *style.Palette) {
	line := box.Row + 1 + index - first
	shown := geometry.rows[index]
	ruled := geometry.rule > 0 && geometry.rule >= first

	if ruled && index >= geometry.rule {
		line++
	}

	if ruled && index == geometry.rule {
		cv.Text(box.Col+1, line-1, strings.Repeat(style.GlyphRule, box.Width-style.BorderCells),
			pal.Style(theme.Border, theme.Surface, false), -1)
	}

	if index == geometry.cursor {
		shown.highlight(pal)
		cv.Fill(box.Col+1, line, box.Width-style.BorderCells, 1, pal.Style(theme.SelectionFg, theme.SelectionBg, false))
	}

	drawMenuRow(cv, box, line, &shown, geometry.inset)
	cv.Mark(box.Col+1, line, box.Width-style.BorderCells, 1, menuItemZone{index: index})
}

// highlight turns the row into the one the cursor shows: every text in the selection colors,
// with the name in bold.
//
// Parameters:
//   - pal: the styles to draw with.
func (r *menuRow) highlight(pal *style.Palette) {
	plain := pal.Style(theme.SelectionFg, theme.SelectionBg, false)

	r.markStyle, r.nameStyle, r.labelStyle = plain, pal.Style(theme.SelectionFg, theme.SelectionBg, true), plain
}

// drawMenuRow draws one entry on its row of a menu: the mark when it has one, the name, and the
// label at the right, such as a source's count or status word. A name too long for the row is
// cut short.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the menu, including its border.
//   - line: the canvas row of the entry.
//   - shown: the entry's texts and styles.
//   - inset: how far the name starts from the menu's left border. The mark goes two cells before
//     the name.
func drawMenuRow(cv *canvas.Canvas, box *layout.Rect, line int, shown *menuRow, inset int) {
	nameCol := box.Col + inset
	labelCol := box.Col + box.Width - menuLabelInset - canvas.Width(shown.label)
	nameWidth := box.Col + box.Width - menuLabelInset - nameCol

	if shown.label != "" {
		nameWidth = labelCol - menuLabelGap - nameCol
	}

	if shown.mark != "" {
		cv.Text(nameCol-layout.Margin, line, shown.mark, shown.markStyle, 1)
	}

	cv.Text(nameCol, line, canvas.Fit(shown.name, nameWidth), shown.nameStyle, nameWidth)
	cv.Text(labelCol, line, shown.label, shown.labelStyle, -1)
}

// menuContent returns how many cells the widest row of a menu needs for its name and label.
//
// Parameters:
//   - rows: the rows of the menu.
//   - labelCells: the least room a label takes, or 0 for a label as wide as its text.
//
// Returns:
//   - int: the width of the widest name, plus the gap and the label when it has one.
func menuContent(rows []menuRow, labelCells int) int {
	widest := 0

	for i := range rows {
		width := canvas.Width(rows[i].name)
		if rows[i].label != "" {
			width += menuLabelGap + max(canvas.Width(rows[i].label), labelCells)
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
func menuRowOf(entry *menuEntry, pal *style.Palette) menuRow {
	look := lookOf(entry.status)
	label, labelTone := menuLabel(entry, &look)

	return menuRow{
		mark:       look.mark,
		name:       entry.name,
		label:      label,
		markStyle:  pal.Style(look.tone, theme.Surface, false),
		nameStyle:  pal.Style(theme.Text, theme.Surface, false),
		labelStyle: pal.Style(labelTone, theme.Surface, false),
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
		return format.Thousands(entry.count), theme.TextDim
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
		return statusLook{mark: style.GlyphStatus, word: "", tone: theme.Success}
	case StatusSignIn:
		return statusLook{mark: style.GlyphSignIn, word: signInCopy, tone: theme.Warning}
	case StatusOffline:
		return statusLook{mark: style.GlyphFailed, word: offlineCopy, tone: theme.Error}
	default:
		// A server not checked yet gets the dim dot.
		return statusLook{mark: style.GlyphStatus, word: "", tone: theme.TextDim}
	}
}
