// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Row is one entry of a menu as it is drawn, with its texts and their styles.
type Row struct {
	// Mark is the status mark before the name, or "" in a menu without marks.
	Mark string
	// Name is the entry's name, such as the display name of a source.
	Name string
	// Label is the count or status word after the name, or "".
	Label string
	// MarkStyle draws the mark before the name.
	MarkStyle canvas.Style
	// NameStyle draws the entry's name.
	NameStyle canvas.Style
	// LabelStyle draws the count or status word at the right.
	LabelStyle canvas.Style
}

// SourceEntry is a source as a source menu lists it, with the key a pick chooses and what its row
// draws.
type SourceEntry struct {
	// Key is the source's key, such as "local" or "subsonic:3".
	Key string
	// Name is the source's display name.
	Name string
	// Mark is the status mark before the name.
	Mark string
	// MarkTone is the color of the mark.
	MarkTone theme.Token
	// Label is the count after the name, the status word of a source that needs attention in
	// its place, or "".
	Label string
	// LabelTone is the color of the label.
	LabelTone theme.Token
}

// Layout is a menu as Draw draws it, with its rows, the cursor, and where the names go.
type Layout struct {
	// BoxTag is the zone a click on the menu's box hits, between and around its entries.
	BoxTag any
	// ItemTag returns the zone a click on the entry at index hits.
	ItemTag func(index int) any
	// Rows are the entries, in order.
	Rows []Row
	// Cursor is the position of the highlighted entry.
	Cursor int
	// Inset is how far the names start from the menu's left border, so they start at the column the
	// menu hangs from, such as under the sort picker's text.
	Inset int
	// Chrome is how many cells of a row are outside the name and its label.
	Chrome int
	// End is the column of the menu's right border for a menu that ends under the last cell of the
	// button it hangs from, such as the add source menu. It is 0 for a menu whose names line up
	// under its picker.
	End int
	// LabelCells is the least room a row's label takes, or 0 for a label as wide as its text.
	LabelCells int
	// Rule is the row a rule shows above, such as the sort menu's Genre…, or 0 for a menu with no
	// rule.
	Rule int
}

// Menu layout, from the source menu and sort menu boards.
const (
	// PlainInset is how far the names of a menu without marks, such as the sort menu, start from
	// its left edge. It covers the border and a space, which lines the names up under the picker's
	// text.
	PlainInset = 2
	// PlainChrome is how many cells the borders and a space on either side of the name take, in a
	// row of a menu without marks or labels.
	PlainChrome = 4
	// LabelGap is the least space between an entry's name and its label.
	LabelGap = 2
	// labelInset is how far the labels end from the menu's right border, one space.
	labelInset = 2
)

// Draw draws an open menu over the top of a panel, on the row under its top border, with a rule
// above the layout's rule row when it has one.
//
// The menu hides the cells under it. Its names start at the picker's column, or its right border is
// at the layout's end column. It moves left when the panel is too narrow for that.
//
// A panel too short for every entry shows the ones around the cursor, and the cursor's entry shows
// in the selection colors.
//
// Each entry takes the clicks on it with the layout's ItemTag, and the box takes the clicks between
// them with BoxTag.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the panel the menu hangs in, including its border.
//   - picker: the column of the picker's text in the panel's top border.
//   - geometry: the menu's rows, its cursor, and where its names go.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, panel *layout.Rect, picker int, geometry *Layout, pal *style.Palette) {
	ruled := 0
	if geometry.Rule > 0 {
		ruled = 1
	}

	rows := min(len(geometry.Rows), panel.Height-2*style.BorderCells-ruled)
	if rows <= 0 {
		return
	}

	content := min(content(geometry.Rows, geometry.LabelCells), panel.Width-style.BorderCells-geometry.Chrome)
	width := content + geometry.Chrome
	col := max(min(picker-geometry.Inset, panel.Col+panel.Width-1-width), panel.Col+1)

	if geometry.End > 0 {
		col = max(min(geometry.End+1, panel.Col+panel.Width-1)-width, panel.Col+1)
	}

	box := layout.Rect{Col: col, Row: panel.Row + 1, Width: width, Height: rows + ruled + style.BorderCells}

	drawBox(cv, &box, geometry, pal)
}

// drawBox draws a menu's box with as many of its entries as the box holds, those around the cursor.
// The box takes the clicks between them with the layout's BoxTag.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the menu, including its border.
//   - geometry: the menu's rows, its cursor, and where its names go.
//   - pal: the styles to draw with.
func drawBox(cv *canvas.Canvas, box *layout.Rect, geometry *Layout, pal *style.Palette) {
	ruled := 0
	if geometry.Rule > 0 {
		ruled = 1
	}

	rows := box.Height - style.BorderCells - ruled

	edge, fill := pal.Style(theme.BorderFocus, theme.Surface, false), pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, box, edge, fill)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, geometry.BoxTag)

	first := paging.Scrolled(0, geometry.Cursor, rows, len(geometry.Rows))
	for i := range rows {
		drawEntry(cv, box, geometry, first, first+i, pal)
	}
}

// drawEntry draws one entry of an open menu on its row, below the rule when the menu has one that
// shows above it. Under the cursor it draws in the selection colors, and it marks the entry for
// clicks.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the menu, including its border.
//   - geometry: the menu's rows, its cursor, and its rule.
//   - first: the first entry that shows.
//   - index: the entry.
//   - pal: the styles to draw with.
func drawEntry(cv *canvas.Canvas, box *layout.Rect, geometry *Layout, first, index int, pal *style.Palette) {
	line := box.Row + 1 + index - first
	shown := geometry.Rows[index]
	ruled := geometry.Rule > 0 && geometry.Rule >= first

	if ruled && index >= geometry.Rule {
		line++
	}

	if ruled && index == geometry.Rule {
		cv.Text(box.Col+1, line-1, strings.Repeat(style.GlyphRule, box.Width-style.BorderCells),
			pal.Style(theme.Border, theme.Surface, false), -1)
	}

	if index == geometry.Cursor {
		shown.Highlight(pal)
		cv.Fill(box.Col+1, line, box.Width-style.BorderCells, 1, pal.Style(theme.SelectionFg, theme.SelectionBg, false))
	}

	DrawRow(cv, box, line, &shown, geometry.Inset)
	cv.Mark(box.Col+1, line, box.Width-style.BorderCells, 1, geometry.ItemTag(index))
}

// Highlight turns the row into the one the cursor shows, with every text in the selection colors
// and the name in bold.
//
// Parameters:
//   - pal: the styles to draw with.
func (r *Row) Highlight(pal *style.Palette) {
	plain := pal.Style(theme.SelectionFg, theme.SelectionBg, false)

	r.MarkStyle, r.NameStyle, r.LabelStyle = plain, pal.Style(theme.SelectionFg, theme.SelectionBg, true), plain
}

// DrawRow draws one entry on its row of a menu. It draws the mark when it has one, the name, and
// the label at the right, such as a source's count or status word. A name too long for the row is
// cut short.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the menu, including its border.
//   - line: the canvas row of the entry.
//   - shown: the entry's texts and styles.
//   - inset: how far the name starts from the menu's left border. The mark goes two cells before
//     the name.
func DrawRow(cv *canvas.Canvas, box *layout.Rect, line int, shown *Row, inset int) {
	nameCol := box.Col + inset
	labelCol := box.Col + box.Width - labelInset - canvas.Width(shown.Label)
	nameWidth := box.Col + box.Width - labelInset - nameCol

	if shown.Label != "" {
		nameWidth = labelCol - LabelGap - nameCol
	}

	if shown.Mark != "" {
		cv.Text(nameCol-layout.Margin, line, shown.Mark, shown.MarkStyle, 1)
	}

	cv.Text(nameCol, line, canvas.Fit(shown.Name, nameWidth), shown.NameStyle, nameWidth)
	cv.Text(labelCol, line, shown.Label, shown.LabelStyle, -1)
}

// content returns how many cells the widest row of a menu needs for its name and label.
//
// Parameters:
//   - rows: the rows of the menu.
//   - labelCells: the least room a label takes, or 0 for a label as wide as its text.
//
// Returns:
//   - int: the width of the widest name, with the gap and the label of a menu with labels.
func content(rows []Row, labelCells int) int {
	widest := 0

	for i := range rows {
		width := canvas.Width(rows[i].Name)
		if rows[i].Label != "" {
			width += LabelGap + max(canvas.Width(rows[i].Label), labelCells)
		}

		widest = max(widest, width)
	}

	return widest
}
