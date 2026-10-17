// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// picker is one picker of the browser cookies, as drawPicker draws it.
type picker struct {
	// value is the chosen entry's name.
	value string
	// fill is the picker's fill.
	fill layout.Rect
	// control is the picker's place in the focus order.
	control int
}

// The dialog draws the open picker menu over itself.
var _ dialog.OverDrawer = (*youtubeDialog)(nil)

// drawCookies draws the browser and profile pickers under the browser cookies, each with its
// chosen entry and the menu arrow, in the accent while its menu is open, and the line in the
// focus color under the picker in focus while no menu is open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *youtubeDialog) drawCookies(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	left, right := choiceFields(box, box.Row+youtubeCookiesRow+d.top()+choiceLabelsRow)
	tones := d.tonesOf(youtubeCookiesControl)

	drawChoiceLabel(cv, &left, browserCopy, tones.label, youtubeBrowserControl, pal)
	drawChoiceLabel(cv, &right, profileCopy, tones.label, youtubeProfileControl, pal)

	for _, each := range []picker{
		{
			fill:    layout.Rect{Col: left.Col, Row: left.Row + 1, Width: left.Width, Height: 1},
			value:   browsers.Title(d.browserName()),
			control: youtubeBrowserControl,
		},
		{
			fill:    layout.Rect{Col: right.Col, Row: right.Row + 1, Width: right.Width, Height: 1},
			value:   d.profileTitle(),
			control: youtubeProfileControl,
		},
	} {
		d.drawPicker(cv, &each, tones, pal)
	}
}

// DrawOver draws the open picker menu over the dialog's box as it shows, in the add source
// menu's style: 4 cells wider than its widest entry, its names lined up with the picker's text,
// and the chosen entry under the cursor. It hangs below the picker, opens above it when the
// dialog area has no room below, and keeps to the area when it has room on neither side. The
// browsers not found on this computer are dimmed. A click on an entry chooses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box as it shows, borders included.
//   - pal: the styles to draw with.
func (d *youtubeDialog) DrawOver(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	if !d.menu.open || d.showsCode() {
		return
	}

	full := youtubeHeight + d.top()

	kept := dialog.KeptRows(full, box.Height, d.Gaps())
	shown := slices.Index(kept, youtubeCookiesRow+d.top()+choiceLabelsRow+1)

	if shown < 0 {
		return
	}

	left, right := choiceFields(box, box.Row+shown)

	fill := left
	if d.menu.control == youtubeProfileControl {
		fill = right
	}

	names, dimmed := d.menuEntries(d.menu.control)
	area := dialogArea(cv.Width(), cv.Height())

	menu.DrawPicker(cv, &area, &fill, &menu.Picker{
		BoxTag: formZone{index: youtubeMenuControl}, ItemTag: youtubeMenuItem, Names: names, Dimmed: dimmed,
		Cursor: d.menu.cursor,
	}, pal)
}

// youtubeMenuItem returns the zone of an entry of the open picker menu: its place after
// youtubeMenuItems in the focus order.
//
// Parameters:
//   - index: the entry's place in the menu.
//
// Returns:
//   - any: the entry's formZone.
func youtubeMenuItem(index int) any {
	return formZone{index: youtubeMenuItems + index}
}

// drawPicker draws one picker: its fill, its chosen entry and the menu arrow, and the focus line
// under it while it has focus and no menu hangs from it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - each: the picker.
//   - tones: the colors of the way's fields, as tonesOf gives them.
//   - pal: the styles to draw with.
func (d *youtubeDialog) drawPicker(cv *canvas.Canvas, each *picker, tones choiceTones, pal *style.Palette) {
	fill := &each.fill

	cv.Fill(fill.Col, fill.Row, fill.Width, 1, pal.Style(theme.Text, theme.SurfaceAlt, false))
	cv.Mark(fill.Col, fill.Row, fill.Width, 1, formZone{index: each.control})

	value, arrow := tones.value, tones.arrow
	if d.menu.open && d.menu.control == each.control {
		value, arrow = theme.Accent, theme.Accent
	}

	room := fill.Width - form.TextInset - pickerArrowInset - 1

	cv.Text(fill.Col+form.TextInset, fill.Row, canvas.Fit(each.value, room), pal.Style(value, theme.SurfaceAlt, false),
		room)
	cv.Text(fill.Col+fill.Width-pickerArrowInset, fill.Row, strings.TrimSpace(style.MenuArrow),
		pal.Style(arrow, theme.SurfaceAlt, false), 1)

	if d.focus == each.control && !d.menu.open {
		drawFocusLine(cv, fill, pal)
	}
}

// choiceFields returns the places of a row's two fields' labels on a line: the left one under the
// row's title, and the right one ending at the dialog's inset, fieldsGap cells after it.
//
// Parameters:
//   - box: the dialog's box.
//   - row: the labels' row.
//
// Returns:
//   - left: the left field's label.
//   - right: the right field's label.
//
//nolint:nonamedreturns // Same-type returns need names.
func choiceFields(box *layout.Rect, row int) (left, right layout.Rect) {
	col := box.Col + dialog.Inset + choiceTextInset
	room := box.Width - dialog.Insets - choiceTextInset - fieldsGap
	wide := (room + 1) / layout.Halves

	return layout.Rect{Col: col, Row: row, Width: wide, Height: 1},
		layout.Rect{Col: col + wide + fieldsGap, Row: row, Width: room - wide, Height: 1}
}

// drawChoiceLabel draws a field's label in tone. A click on it focuses the field.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the label's place.
//   - label: the label.
//   - tone: the color, as tonesOf gives it.
//   - control: the field's place in the focus order.
//   - pal: the styles to draw with.
func drawChoiceLabel(
	cv *canvas.Canvas, place *layout.Rect, label string, tone theme.Token, control int, pal *style.Palette,
) {
	cv.Text(place.Col, place.Row, canvas.Fit(label, place.Width), pal.Style(tone, theme.Surface, false), place.Width)
	cv.Mark(place.Col, place.Row, place.Width, 1, formZone{index: control})
}

// drawFocusLine draws the line in the focus color under a control in focus, such as the browser
// picker.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - fill: the control's fill.
//   - pal: the styles to draw with.
func drawFocusLine(cv *canvas.Canvas, fill *layout.Rect, pal *style.Palette) {
	line := pal.Style(theme.BorderFocus, theme.Surface, false)
	for i := range fill.Width {
		cv.Text(fill.Col+i, fill.Row+1, style.GlyphUnderline, line, 1)
	}
}
