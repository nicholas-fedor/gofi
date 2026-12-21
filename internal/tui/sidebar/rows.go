// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sidebar

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// View is a view as the sidebar lists it.
type View struct {
	// Icon is the glyph before the title, such as ◉ for Albums.
	Icon string
	// Title names the view.
	Title string
	// Note follows the title, such as the length of the queue, or is "".
	Note string
	// Number is the view's number, which is the key that opens it, which the row shows at its
	// right.
	Number int
	// Header reports whether the view shows as the SOURCES header after a blank row.
	Header bool
}

// List is one of gofi's built-in lists as the sidebar lists it, below the views.
type List struct {
	// Icon is the glyph before the title, such as ☆ for Favorites.
	Icon string
	// Title names the list.
	Title string
	// Ref is the list's Ref, which its row opens.
	Ref string
}

// ListZone is a built-in list's row of the sidebar, which a click opens the detail.
type ListZone struct {
	// Ref is the list's Ref.
	Ref string
}

// Source is a source as the sidebar lists it.
type Source struct {
	// Name names the source.
	Name string
	// Mark is the status mark, such as a filled dot for a connected source.
	Mark string
	// Label sits at the right, such as the source's count of what the open view counts or its
	// status word, or is "".
	Label string
	// Tone colors the mark.
	Tone theme.Token
	// LabelTone colors the label.
	LabelTone theme.Token
}

// rowLook is how a row of the sidebar shows.
type rowLook int

// item is one row of the sidebar as it is drawn, with its texts and their styles.
type item struct {
	// icon is the glyph before the name, such as a view's icon or a source's status mark.
	icon string
	// name is the name of the view or the source.
	name string
	// note follows the name, such as the length of the queue, or is "".
	note string
	// label sits at the right, such as a view's key or a source's count, or is "".
	label string
	// iconStyle draws the icon before the name.
	iconStyle canvas.Style
	// nameStyle draws the row's name.
	nameStyle canvas.Style
	// noteStyle draws the word after the name.
	noteStyle canvas.Style
	// labelStyle draws the count at the right.
	labelStyle canvas.Style
}

// How a row of the sidebar shows.
const (
	// plainRow keeps the row's own styles.
	plainRow rowLook = iota
	// selectedRow is the selection colors with the accent marker at the left edge.
	selectedRow
	// cursorRow is the selection colors without the marker, under the cursor.
	cursorRow
)

// Row layout, from the full layout boards.
const (
	// sourcesHeader is the SOURCES header, which stands for the Sources view.
	sourcesHeader = "SOURCES"
	// sidebarIconInset is how far the icons start from the inside of the sidebar's border.
	sidebarIconInset = 2
	// sidebarNameInset is how far the names start from the inside of the sidebar's border.
	sidebarNameInset = 4
	// sidebarEndInset is how far the labels end from the inside of the sidebar's right border.
	sidebarEndInset = 1
)

// item returns how the view's row shows, with its icon, its title and note, and its number at the
// right.
//
// The Sources view shows as the SOURCES header with its number.
//
// Parameters:
//   - pal: the styles on the sidebar's surface.
//
// Returns:
//   - *item: the row.
func (v *View) item(pal *style.Palette) *item {
	label := strconv.Itoa(v.Number)

	if v.Header {
		return &item{
			icon: "", name: sourcesHeader, note: "", label: label, iconStyle: pal.Dim, nameStyle: pal.DimBold,
			noteStyle: pal.Dim, labelStyle: pal.Dim,
		}
	}

	return &item{
		icon: v.Icon, name: v.Title, note: v.Note, label: label, iconStyle: pal.Muted,
		nameStyle: pal.Text, noteStyle: pal.Dim, labelStyle: pal.Dim,
	}
}

// item returns how the list's row shows, with its icon and its title and no key at the right.
//
// Parameters:
//   - pal: the styles on the sidebar's surface.
//
// Returns:
//   - *item: the row.
func (l *List) item(pal *style.Palette) *item {
	return &item{
		icon: l.Icon, name: l.Title, note: "", label: "", iconStyle: pal.Muted, nameStyle: pal.Text,
		noteStyle: pal.Dim, labelStyle: pal.Dim,
	}
}

// item returns how the source's row shows, with its status mark, its name, and its label at the
// right.
//
// Parameters:
//   - pal: the styles on the sidebar's surface.
//
// Returns:
//   - *item: the row.
func (s *Source) item(pal *style.Palette) *item {
	return &item{
		icon: s.Mark, name: s.Name, note: "", label: s.Label,
		iconStyle: pal.Style(s.Tone, theme.Surface, false), nameStyle: pal.Text,
		noteStyle: pal.Dim, labelStyle: pal.Style(s.LabelTone, theme.Surface, false),
	}
}

// drawRow draws one row of the sidebar as it looks, with the icon, the name and its note, and the
// label at the right.
//
// A selected row and the row under the cursor take the selection colors across the inside of the
// sidebar, with every text in them and the name in bold, and a selected row the accent marker at
// its left edge. A row without an icon, such as the SOURCES header, starts its name where the icons
// do.
//
// A name too long for the row is cut short, and its note is left out when it does not fit.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the sidebar.
//   - row: the canvas row.
//   - item: the row's texts and styles.
//   - look: how the row shows.
//   - pal: the styles to draw with.
func drawRow(
	cv *canvas.Canvas, inside *layout.Rect, row int, item *item, look rowLook, pal *style.Palette,
) {
	shown := *item

	if look != plainRow {
		plain := pal.Style(theme.SelectionFg, theme.SelectionBg, false)

		cv.Fill(inside.Col, row, inside.Width, 1, plain)

		shown.iconStyle, shown.noteStyle, shown.labelStyle = plain, plain, plain
		shown.nameStyle = pal.Style(theme.SelectionFg, theme.SelectionBg, true)
	}

	if look == selectedRow {
		cv.Text(inside.Col, row, style.GlyphSelected, pal.Style(theme.Accent, theme.SelectionBg, false), 1)
	}

	iconCol := inside.Col + sidebarIconInset
	end := inside.Col + inside.Width - sidebarEndInset
	labelCol := end - canvas.Width(shown.label)

	nameCol := iconCol
	if shown.icon != "" {
		nameCol = inside.Col + sidebarNameInset

		cv.Text(iconCol, row, shown.icon, shown.iconStyle, 1)
	}

	nameEnd := end
	if shown.label != "" {
		nameEnd = labelCol - menu.LabelGap
	}

	col := nameCol + cv.FitText(nameCol, row, shown.name, shown.nameStyle, nameEnd-nameCol)

	if note := " " + shown.note; shown.note != "" && col+canvas.Width(note) <= nameEnd {
		cv.Text(col, row, note, shown.noteStyle, -1)
	}

	cv.Text(labelCol, row, shown.label, shown.labelStyle, -1)
}
