// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// tokenLook is how one token row of the theme editor is drawn.
type tokenLook struct {
	// fill is the row's background, or nil for a row on the surface.
	fill *canvas.Style
	// name is the style of the token's name.
	name canvas.Style
	// value is the style of the token's color.
	value canvas.Style
	// fail is the style of the mark of a token below the contrast policy.
	fail canvas.Style
}

// channelSpot is one of the theme editor's R, G and B steppers as it is drawn.
type channelSpot struct {
	// value is the channel's value, three cells wide.
	value string
	// control is the stepper's place in the editor's focus order.
	control int
	// focused reports whether the stepper has focus.
	focused bool
}

// Layout of the theme editor, from its boards, in cells from the box's top left corner or from
// the left inset.
const (
	// editorWidth is the editor's width, borders included.
	editorWidth = 84
	// editorHeight is the editor's height, borders included.
	editorHeight = 23
	// editorNameRow is the row of the Name field and the appearance choice.
	editorNameRow = 2
	// editorNameField is where the Name field's fill starts from the left inset.
	editorNameField = 6
	// editorNameCells is the width of the Name field.
	editorNameCells = 30
	// editorModeGap is the blank cells between the Appearance label and its choice.
	editorModeGap = 2
	// editorListRow is the row of the first token.
	editorListRow = 4
	// editorColumnStride is how far the second column of tokens starts from the first.
	editorColumnStride = 40
	// editorRowCells is the width of a token row, which the cursor row fills.
	editorRowCells = 38
	// editorSwatchInset is where a token's swatch starts in its row.
	editorSwatchInset = 1
	// editorTokenInset is where a token's name starts in its row.
	editorTokenInset = 4
	// editorTokenCells is the most cells a token's name takes.
	editorTokenCells = 23
	// editorValueInset is where a token's color starts in its row.
	editorValueInset = 28
	// editorValueEnd is the cell after the last one a token's color takes in its row. A longer
	// color, such as an ANSI name, starts further left, so it ends there.
	editorValueEnd = 35
	// editorFailInset is where the mark of a token below the contrast policy goes in its row.
	editorFailInset = 36
	// editorDetailRow is the row of the token under the cursor, its hex field and its steppers.
	editorDetailRow = 15
	// editorHexField is where the hex field's fill starts from the left inset.
	editorHexField = 16
	// editorHexCells is the width of the hex field.
	editorHexCells = 10
	// editorStepperInset is where the R stepper's label starts from the left inset.
	editorStepperInset = 41
	// editorStepperStride is how far each stepper's label starts from the one before.
	editorStepperStride = 13
	// editorStepperGap is the cells from a stepper's label to its box.
	editorStepperGap = 2
	// editorStatusRow is the row of the contrast check.
	editorStatusRow = 17
	// editorPairsRow is the row of the pairs below the contrast policy.
	editorPairsRow = 18
	// editorPairsInset is where the pairs start from the left inset, under the status text.
	editorPairsInset = 2
	// editorKeysRow is the row of the key line and the buttons.
	editorKeysRow = 20
	// editorBlankAboveKeys is the blank row above the key line.
	editorBlankAboveKeys = editorKeysRow - 1
	// editorBlankBelowList is the blank row between the token list and the token under the
	// cursor.
	editorBlankBelowList = editorDetailRow - 1
	// editorBlankBelowKeys is the blank row below the key line.
	editorBlankBelowKeys = editorKeysRow + 1
	// channelCells is the width of a stepper's value.
	channelCells = 3
)

// channelLabels returns the labels of the R, G and B steppers, in the order they show.
//
// Returns:
//   - []string: R, G and B.
func channelLabels() []string {
	return []string{"R", "G", "B"}
}

// draw draws the editor in the middle of area: the Name field and the appearance choice, the
// 20 tokens in two columns of ten with their swatches and colors, the token under the cursor
// with its hex field and its R, G and B steppers, the contrast check with the pairs below the
// policy, and the key line with Cancel and Save.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the editor shows over.
//   - pal: the styles to draw with.
func (d *themeEditor) draw(cv *canvas.Canvas, area *rect, pal *palette) {
	box := drawFlowDialog(cv, area, d.title, editorWidth, editorHeight, pal)
	inside := rect{col: box.col + dialogInset, row: box.row, width: box.width - dialogInsets, height: box.height}

	d.drawNameRow(cv, &inside, pal)

	for i := range theme.Tokens() {
		d.drawToken(cv, &inside, i, pal)
	}

	d.drawDetail(cv, &inside, pal)

	status, pairs := d.contrastStatus()
	room := inside.width - editorPairsInset

	drawStatus(cv, inside.col, inside.row+editorStatusRow, inside.width, &status, pal)
	cv.Text(inside.col+editorPairsInset, inside.row+editorPairsRow, canvas.Fit(pairs, room),
		pal.style(theme.TextDim, theme.Surface, false), room)

	keys := inside.width - buttonWidth(cancelCopy) - buttonWidth(saveCopy) - dialogButtonGap*halves
	cv.Text(inside.col, inside.row+editorKeysRow, canvas.Fit(editorKeysCopy, keys),
		pal.style(theme.TextDim, theme.Surface, false), keys)
	drawButtonRow(cv, &rect{col: inside.col, row: inside.row + editorKeysRow, width: inside.width, height: 1}, nil,
		[]button{
			{
				tag: themeEditorZone{control: editorCancelControl, item: 0}, label: cancelCopy, kind: buttonPlain,
				focused: d.focus.at == editorCancelControl,
			},
			{
				tag: themeEditorZone{control: editorSaveControl, item: 0}, label: saveCopy, kind: buttonPrimary,
				focused: d.focus.at == editorSaveControl,
			},
		}, pal)
}

// drawOver draws Discard changes, while it shows, in the middle of the editor as it shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the editor's box as it shows, borders included.
//   - pal: the styles to draw with.
func (d *themeEditor) drawOver(cv *canvas.Canvas, box *rect, pal *palette) {
	if d.confirm != nil {
		d.confirm.draw(cv, box, pal)
	}
}

// gaps returns the editor's blank rows in the order a short window leaves them out: the one
// above the key line, the one below the top border, the one below the token list, and the one
// below the key line.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *themeEditor) gaps() []int {
	return []int{editorBlankAboveKeys, 1, editorBlankBelowList, editorBlankBelowKeys}
}

// drawNameRow draws the Name field at the left and the appearance choice at the right, the
// chosen appearance on the accent, underlined while the choice has focus.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the editor's columns inside its insets, from its top row.
//   - pal: the styles to draw with.
func (d *themeEditor) drawNameRow(cv *canvas.Canvas, inside *rect, pal *palette) {
	row := inside.row + editorNameRow
	label := pal.style(theme.TextMuted, theme.Surface, false)

	cv.Text(inside.col, row, nameLabel, label, -1)
	drawFormField(cv, &rect{col: inside.col + editorNameField, row: row, width: editorNameCells, height: 1},
		&formField{
			tag: themeEditorZone{control: editorNameControl, item: 0}, field: &d.name, label: nameLabel,
			focused: d.focus.at == editorNameControl,
		}, pal)

	pills := make([]segment, 0, len(d.modes))
	chosen := 0

	for i, mode := range d.modes {
		style := pal.style(theme.TextMuted, theme.SurfaceAlt, false)
		if mode == d.appearance {
			style, chosen = pal.style(theme.AccentFg, theme.Accent, true), i
		}

		pills = append(pills, segment{style: style, text: " " + appearanceLabel(mode.String()) + " "})
	}

	cols := drawRightAligned(cv, inside.col+inside.width, row, pillGap, pills)

	for i := range pills {
		cv.Mark(cols[i], row, canvas.Width(pills[i].text), 1, themeEditorZone{control: editorModeControl, item: i})
	}

	if d.focus.at == editorModeControl {
		focused := pills[chosen].style

		focused.Underline = true

		cv.Text(cols[chosen]+1, row, appearanceLabel(d.modes[chosen].String()), focused, -1)
	}

	cv.Text(cols[0]-editorModeGap-canvas.Width(appearanceTitle), row, appearanceTitle, label, -1)
}

// drawToken draws one token row: its swatch, its name, its color, and a mark in the error color
// when it is drawn in a pair below the contrast policy. The cursor row takes the selection
// colors while the list has focus, and the alternate surface with its name in bold while
// another control has it. A click on a row moves the cursor to it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the editor's columns inside its insets, from its top row.
//   - at: the token's place in design order.
//   - pal: the styles to draw with.
func (d *themeEditor) drawToken(cv *canvas.Canvas, inside *rect, at int, pal *palette) {
	tok := theme.Tokens()[at]
	col := inside.col + at/tokenColumnRows*editorColumnStride
	row := inside.row + editorListRow + at%tokenColumnRows
	look := d.tokenLook(at, pal)

	if look.fill != nil {
		cv.Fill(col, row, editorRowCells, 1, *look.fill)
	}

	cv.Fill(col+editorSwatchInset, row, swatchCells, 1, canvas.Style{
		FG: nil, BG: d.draft.Color(tok), Bold: false, Italic: false, Underline: false,
	})
	cv.Text(col+editorTokenInset, row, string(tok), look.name, editorTokenCells)

	value := d.values[tok]
	cv.Text(min(col+editorValueInset, col+editorValueEnd-canvas.Width(value)), row, value, look.value, -1)

	if d.failing(tok) {
		cv.Text(col+editorFailInset, row, glyphFailed, look.fail, 1)
	}

	cv.Mark(col, row, editorRowCells, 1, themeEditorZone{control: editorListControl, item: at})
}

// tokenLook returns how a token row is drawn.
//
// Parameters:
//   - at: the token's place in design order.
//   - pal: the styles to draw with.
//
// Returns:
//   - tokenLook: the row's styles.
func (d *themeEditor) tokenLook(at int, pal *palette) tokenLook {
	switch {
	case at != d.cursor:
		return tokenLook{
			fill: nil, name: pal.style(theme.Text, theme.Surface, false),
			value: pal.style(theme.TextMuted, theme.Surface, false), fail: pal.style(theme.Error, theme.Surface, false),
		}
	case d.focus.at == editorListControl:
		return tokenLook{
			fill: &pal.cursor, name: pal.cursorBold, value: pal.cursor,
			fail: pal.style(theme.Error, theme.SelectionBg, false),
		}
	default:
		fill := pal.style(theme.Text, theme.SurfaceAlt, false)

		return tokenLook{
			fill: &fill, name: pal.style(theme.Text, theme.SurfaceAlt, true),
			value: pal.style(theme.TextMuted, theme.SurfaceAlt, false),
			fail:  pal.style(theme.Error, theme.SurfaceAlt, false),
		}
	}
}

// drawDetail draws the token under the cursor: its name, the hex field of its color, and the R,
// G and B steppers of its channels. A color the terminal sets has no channels, so its steppers
// show no value.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the editor's columns inside its insets, from its top row.
//   - pal: the styles to draw with.
func (d *themeEditor) drawDetail(cv *canvas.Canvas, inside *rect, pal *palette) {
	row := inside.row + editorDetailRow
	label := pal.style(theme.TextMuted, theme.Surface, false)

	cv.Text(inside.col, row, string(d.token()), label, editorHexField-1)
	drawFormField(cv, &rect{col: inside.col + editorHexField, row: row, width: editorHexCells, height: 1},
		&formField{
			tag: themeEditorZone{control: editorHexControl, item: 0}, field: &d.hex, label: string(d.token()),
			focused: d.focus.at == editorHexControl,
		}, pal)

	rgb, fixed := d.rgb()

	for i, name := range channelLabels() {
		value := fmt.Sprintf("%*s", channelCells, "")
		if fixed {
			value = fmt.Sprintf("%*d", channelCells, []uint8{rgb.R, rgb.G, rgb.B}[i])
		}

		col := inside.col + editorStepperInset + i*editorStepperStride

		cv.Text(col, row, name, label, -1)
		drawChannel(cv, col+editorStepperGap, row, &channelSpot{
			value: value, control: editorRedControl + i, focused: d.focus.at == editorRedControl+i,
		}, pal)
	}
}

// drawChannel draws a stepper of a color channel in the Settings view's stepper style: its value
// between the arrows that step it, on the alternate surface, the value underlined while the
// stepper has focus. A click on an arrow steps the channel, and a click on the value focuses
// the stepper.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the stepper's first column.
//   - row: the row.
//   - spot: the stepper's value, its control and whether it has focus.
//   - pal: the styles to draw with.
func drawChannel(cv *canvas.Canvas, col, row int, spot *channelSpot, pal *palette) {
	arrow, shown := pal.style(theme.TextMuted, theme.SurfaceAlt, false), pal.style(theme.Text, theme.SurfaceAlt, false)
	underlined := shown

	underlined.Underline = spot.focused

	start := col

	for _, seg := range []segment{
		{style: shown, text: " "},
		{style: arrow, text: glyphStepDown},
		{style: shown, text: " "},
		{style: underlined, text: spot.value},
		{style: shown, text: " "},
		{style: arrow, text: glyphStepUp},
		{style: shown, text: " "},
	} {
		col += cv.Text(col, row, seg.text, seg.style, -1)
	}

	cv.Mark(start, row, col-start, 1, themeEditorZone{control: spot.control, item: 0})
	cv.Mark(start, row, borderCells, 1, themeEditorZone{control: spot.control, item: -1})
	cv.Mark(col-borderCells, row, borderCells, 1, themeEditorZone{control: spot.control, item: 1})
}
