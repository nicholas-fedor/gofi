// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// picker is one picker of the browser cookies, as the dialog draws it.
type picker struct {
	// value is the chosen entry's name.
	value string
	// fill is the picker's fill.
	fill layout.Rect
	// control is the picker's place in the focus order.
	control int
}

// drawCookies draws the browser and profile pickers under the browser cookies. Each shows its
// chosen entry and the menu arrow, in the accent while its menu is open. While no menu is open,
// the line in the focus color shows under the picker in focus.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box.
//   - pal: the styles to draw with.
func (f *youTubeForm) drawCookies(cv *canvas.Canvas, rect *layout.Rect, pal *style.Palette) {
	left, right := choiceFields(rect, rect.Row+cookiesRow+f.top()+choiceLabelsRow)
	tones := f.tonesOf(cookiesControl)

	drawChoiceLabel(cv, &left, browserCopy, tones.label, browserControl, pal)
	drawChoiceLabel(cv, &right, profileCopy, tones.label, profileControl, pal)

	for _, each := range []picker{
		{
			fill:    layout.Rect{Col: left.Col, Row: left.Row + 1, Width: left.Width, Height: 1},
			value:   browsers.Title(f.browserName()),
			control: browserControl,
		},
		{
			fill:    layout.Rect{Col: right.Col, Row: right.Row + 1, Width: right.Width, Height: 1},
			value:   f.profileTitle(),
			control: profileControl,
		},
	} {
		f.drawPicker(cv, &each, tones, pal)
	}
}

// DrawOver draws the open picker menu over the dialog's box as it shows, in the add source
// menu's style: 4 cells wider than its widest entry, its names lined up with the picker's text,
// and the chosen entry under the cursor. It hangs below the picker. It opens above the picker when
// the dialog area has no room below, and keeps to the area when it has room on neither side. The
// browsers not found on this computer are dimmed. A click on an entry chooses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over, which the menu keeps to.
//   - rect: the dialog's box as it shows, borders included.
//   - pal: the styles to draw with.
func (f *youTubeForm) DrawOver(cv *canvas.Canvas, area, rect *layout.Rect, pal *style.Palette) {
	if !f.menu.open {
		return
	}

	full := dialogHeight + f.top()

	kept := box.KeptRows(full, rect.Height, f.Gaps())
	shown := slices.Index(kept, cookiesRow+f.top()+choiceLabelsRow+1)

	if shown < 0 {
		return
	}

	left, right := choiceFields(rect, rect.Row+shown)

	fill := left
	if f.menu.control == profileControl {
		fill = right
	}

	names, dimmed := f.menuEntries(f.menu.control)

	menu.DrawPicker(cv, area, &fill, &menu.Picker{
		BoxTag: dialog.ControlZone{Index: menuControl}, ItemTag: menuItem, Names: names, Dimmed: dimmed,
		Cursor: f.menu.cursor,
	}, pal)
}

// menuItem returns the zone of an entry of the open picker menu. The entry's place in the focus
// order is its place in the menu plus 10, which puts the entries after the menu's box.
//
// Parameters:
//   - index: the entry's place in the menu.
//
// Returns:
//   - any: the entry's [dialog.ControlZone].
func menuItem(index int) any {
	return dialog.ControlZone{Index: menuItems + index}
}

// drawPicker draws one picker: its fill, its chosen entry and the menu arrow, and the focus line
// under it while it has focus and no menu hangs from it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - each: the picker.
//   - tones: the colors of the way's fields, which are dim while its row is not checked.
//   - pal: the styles to draw with.
func (f *youTubeForm) drawPicker(cv *canvas.Canvas, each *picker, tones choiceTones, pal *style.Palette) {
	fill := &each.fill

	cv.Fill(fill.Col, fill.Row, fill.Width, 1, pal.Style(theme.Text, theme.SurfaceAlt, false))
	cv.Mark(fill.Col, fill.Row, fill.Width, 1, dialog.ControlZone{Index: each.control})

	value, arrow := tones.value, tones.arrow
	if f.menu.open && f.menu.control == each.control {
		value, arrow = theme.Accent, theme.Accent
	}

	room := fill.Width - form.TextInset - pickerArrowInset - 1

	cv.Text(fill.Col+form.TextInset, fill.Row, canvas.Fit(each.value, room), pal.Style(value, theme.SurfaceAlt, false),
		room)
	cv.Text(fill.Col+fill.Width-pickerArrowInset, fill.Row, strings.TrimSpace(style.MenuArrow),
		pal.Style(arrow, theme.SurfaceAlt, false), 1)

	if f.focus == each.control && !f.menu.open {
		drawFocusLine(cv, fill, pal)
	}
}

// choiceFields returns the places of a row's two fields' labels on a line: the left one under the
// row's title, and the right one ending at the dialog's inset, 2 blank cells after the left one.
//
// Parameters:
//   - rect: the dialog's box.
//   - row: the labels' row.
//
// Returns:
//   - left: the left field's label.
//   - right: the right field's label.
//
//nolint:nonamedreturns // Same-type returns need names.
func choiceFields(rect *layout.Rect, row int) (left, right layout.Rect) {
	col := rect.Col + box.Inset + choiceTextInset
	room := rect.Width - box.Insets - choiceTextInset - fieldsGap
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
//   - tone: the color, which is dim while the field's row is not checked.
//   - control: the field's place in the focus order.
//   - pal: the styles to draw with.
func drawChoiceLabel(
	cv *canvas.Canvas, place *layout.Rect, label string, tone theme.Token, control int, pal *style.Palette,
) {
	cv.Text(place.Col, place.Row, canvas.Fit(label, place.Width), pal.Style(tone, theme.Surface, false), place.Width)
	cv.Mark(place.Col, place.Row, place.Width, 1, dialog.ControlZone{Index: control})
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
