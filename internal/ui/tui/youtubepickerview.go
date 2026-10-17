// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// picker is one picker of the browser cookies, as drawPicker draws it.
type picker struct {
	// value is the chosen entry's name.
	value string
	// fill is the picker's fill.
	fill rect
	// control is the picker's place in the focus order.
	control int
}

// The dialog draws the open picker menu over itself.
var _ overDrawer = (*youtubeDialog)(nil)

// drawCookies draws the browser and profile pickers under the browser cookies, each with its
// chosen entry and the menu arrow, in the accent while its menu is open, and the line in the
// focus color under the picker in focus while no menu is open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *youtubeDialog) drawCookies(cv *canvas.Canvas, box *rect, pal *palette) {
	left, right := choiceFields(box, box.row+youtubeCookiesRow+d.top()+choiceLabelsRow)
	tones := d.tonesOf(youtubeCookiesControl)

	drawChoiceLabel(cv, &left, browserCopy, tones.label, youtubeBrowserControl, pal)
	drawChoiceLabel(cv, &right, profileCopy, tones.label, youtubeProfileControl, pal)

	for _, each := range []picker{
		{
			fill:    rect{col: left.col, row: left.row + 1, width: left.width, height: 1},
			value:   browsers.Title(d.browserName()),
			control: youtubeBrowserControl,
		},
		{
			fill:    rect{col: right.col, row: right.row + 1, width: right.width, height: 1},
			value:   d.profileTitle(),
			control: youtubeProfileControl,
		},
	} {
		d.drawPicker(cv, &each, tones, pal)
	}
}

// drawOver draws the open picker menu over the dialog's box as it shows, in the add source
// menu's style: 4 cells wider than its widest entry, its names lined up with the picker's text,
// and the chosen entry under the cursor. It hangs below the picker, opens above it when the
// dialog area has no room below, and keeps to the area when it has room on neither side. The
// browsers not found on this computer are dimmed. A click on an entry chooses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box as it shows, borders included.
//   - pal: the styles to draw with.
func (d *youtubeDialog) drawOver(cv *canvas.Canvas, box *rect, pal *palette) {
	if !d.menu.open || d.showsCode() {
		return
	}

	full := youtubeHeight + d.top()

	kept := keptRows(full, box.height, d.gaps())
	shown := slices.Index(kept, youtubeCookiesRow+d.top()+choiceLabelsRow+1)

	if shown < 0 {
		return
	}

	left, right := choiceFields(box, box.row+shown)

	fill := left
	if d.menu.control == youtubeProfileControl {
		fill = right
	}

	names, dimmed := d.menuEntries(d.menu.control)
	area := dialogArea(cv.Width(), cv.Height())

	drawPickerMenu(cv, &area, &fill, &pickerRows{names: names, dimmed: dimmed, cursor: d.menu.cursor}, pal)
}

// drawPicker draws one picker: its fill, its chosen entry and the menu arrow, and the focus line
// under it while it has focus and no menu hangs from it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - each: the picker.
//   - tones: the colors of the way's fields, as tonesOf gives them.
//   - pal: the styles to draw with.
func (d *youtubeDialog) drawPicker(cv *canvas.Canvas, each *picker, tones choiceTones, pal *palette) {
	fill := &each.fill

	cv.Fill(fill.col, fill.row, fill.width, 1, pal.style(theme.Text, theme.SurfaceAlt, false))
	cv.Mark(fill.col, fill.row, fill.width, 1, formZone{index: each.control})

	value, arrow := tones.value, tones.arrow
	if d.menu.open && d.menu.control == each.control {
		value, arrow = theme.Accent, theme.Accent
	}

	room := fill.width - fieldTextInset - pickerArrowInset - 1

	cv.Text(fill.col+fieldTextInset, fill.row, canvas.Fit(each.value, room), pal.style(value, theme.SurfaceAlt, false),
		room)
	cv.Text(fill.col+fill.width-pickerArrowInset, fill.row, strings.TrimSpace(menuArrow),
		pal.style(arrow, theme.SurfaceAlt, false), 1)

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
func choiceFields(box *rect, row int) (left, right rect) {
	col := box.col + dialogInset + choiceTextInset
	room := box.width - dialogInsets - choiceTextInset - fieldsGap
	wide := (room + 1) / halves

	return rect{col: col, row: row, width: wide, height: 1},
		rect{col: col + wide + fieldsGap, row: row, width: room - wide, height: 1}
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
func drawChoiceLabel(cv *canvas.Canvas, place *rect, label string, tone theme.Token, control int, pal *palette) {
	cv.Text(place.col, place.row, canvas.Fit(label, place.width), pal.style(tone, theme.Surface, false), place.width)
	cv.Mark(place.col, place.row, place.width, 1, formZone{index: control})
}

// drawFocusLine draws the line in the focus color under a control in focus, such as the browser
// picker.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - fill: the control's fill.
//   - pal: the styles to draw with.
func drawFocusLine(cv *canvas.Canvas, fill *rect, pal *palette) {
	line := pal.style(theme.BorderFocus, theme.Surface, false)
	for i := range fill.width {
		cv.Text(fill.col+i, fill.row+1, glyphUnderline, line, 1)
	}
}
