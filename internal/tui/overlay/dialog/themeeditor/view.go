// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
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

// Draw draws the editor in the middle of area:
//   - the Name field and the appearance choice.
//   - the 20 tokens in two columns of ten, with their swatches and colors.
//   - the token under the cursor, with its hex field and its R, G and B steppers.
//   - the contrast check, with the pairs below the policy.
//   - the key line, with Cancel and Save.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the editor shows over.
//   - pal: the styles to draw with.
func (d *editor) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, d.title, editorWidth, editorHeight, pal)
	inside := layout.Rect{
		Col: rect.Col + box.Inset, Row: rect.Row, Width: rect.Width - box.Insets, Height: rect.Height,
	}

	d.drawNameRow(cv, &inside, pal)

	for i := range theme.Tokens() {
		d.drawToken(cv, &inside, i, pal)
	}

	d.drawDetail(cv, &inside, pal)

	status, pairs := d.contrastStatus()
	room := inside.Width - editorPairsInset

	form.DrawStatus(cv, inside.Col, inside.Row+editorStatusRow, inside.Width, &status, pal)
	cv.Text(inside.Col+editorPairsInset, inside.Row+editorPairsRow, canvas.Fit(pairs, room),
		pal.Style(theme.TextDim, theme.Surface, false), room)

	keys := inside.Width - form.ButtonWidth(box.CancelCopy) - form.ButtonWidth(box.SaveCopy) -
		box.ButtonGap*layout.Halves
	cv.Text(inside.Col, inside.Row+editorKeysRow, canvas.Fit(editorKeysCopy, keys),
		pal.Style(theme.TextDim, theme.Surface, false), keys)

	buttons := layout.Rect{Col: inside.Col, Row: inside.Row + editorKeysRow, Width: inside.Width, Height: 1}
	form.DrawButtonRow(cv, &buttons, nil,
		[]form.Button{
			{
				Tag: dialog.EditorZone{Control: cancelControl, Item: 0}, Label: box.CancelCopy,
				Kind: form.ButtonPlain, Focused: d.focus.At == cancelControl,
			},
			{
				Tag: dialog.EditorZone{Control: saveControl, Item: 0}, Label: box.SaveCopy,
				Kind: form.ButtonPrimary, Focused: d.focus.At == saveControl,
			},
		}, pal)
}

// DrawOver draws Discard changes, while it shows, in the middle of the editor as it shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the editor's box as it shows, borders included.
//   - pal: the styles to draw with.
func (d *editor) DrawOver(cv *canvas.Canvas, _, rect *layout.Rect, pal *style.Palette) {
	if d.confirm != nil {
		d.confirm.Draw(cv, rect, pal)
	}
}

// Gaps returns the editor's blank rows in the order a short window leaves them out:
//   - the one above the key line.
//   - the one below the top border.
//   - the one below the token list.
//   - the one below the key line.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *editor) Gaps() []int {
	return []int{editorBlankAboveKeys, 1, editorBlankBelowList, editorBlankBelowKeys}
}

// drawNameRow draws the Name field at the left and the appearance choice at the right. The
// chosen appearance is on the accent, underlined while the choice has focus.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the editor's columns inside its insets, from its top row.
//   - pal: the styles to draw with.
func (d *editor) drawNameRow(cv *canvas.Canvas, inside *layout.Rect, pal *style.Palette) {
	row := inside.Row + editorNameRow
	label := pal.Style(theme.TextMuted, theme.Surface, false)

	cv.Text(inside.Col, row, form.NameCopy, label, -1)
	form.DrawField(cv, &layout.Rect{Col: inside.Col + editorNameField, Row: row, Width: editorNameCells, Height: 1},
		&form.Field{
			Tag: dialog.EditorZone{Control: nameControl, Item: 0}, Input: &d.name, Label: form.NameCopy,
			Focused: d.focus.At == nameControl, Width: 0, Beside: false,
		}, pal)

	pills := make([]style.Segment, 0, len(d.modes))
	chosen := 0

	for i, mode := range d.modes {
		paint := pal.Style(theme.TextMuted, theme.SurfaceAlt, false)
		if mode == d.appearance {
			paint, chosen = pal.Style(theme.AccentFg, theme.Accent, true), i
		}

		pills = append(pills, style.Segment{Style: paint, Text: " " + caption.AppearanceLabel(mode.String()) + " "})
	}

	cols := style.DrawRightAligned(cv, inside.Col+inside.Width, row, style.PillGap, pills)

	for i := range pills {
		cv.MarkHover(cols[i], row, canvas.Width(pills[i].Text), 1, dialog.EditorZone{Control: modeControl, Item: i})
	}

	if d.focus.At == modeControl {
		focused := pills[chosen].Style

		focused.Underline = true

		cv.Text(cols[chosen]+1, row, caption.AppearanceLabel(d.modes[chosen].String()), focused, -1)
	}

	cv.Text(cols[0]-editorModeGap-canvas.Width(caption.AppearanceCopy), row, caption.AppearanceCopy, label, -1)
}

// drawToken draws one token row: its swatch, its name and its color. A token drawn in a pair
// below the contrast policy gets a mark in the error color. The cursor row takes the selection
// colors while the list has focus. While another control has focus, the cursor row takes the
// alternate surface with its name in bold. A click on a row moves the cursor to it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the editor's columns inside its insets, from its top row.
//   - at: the token's place in design order.
//   - pal: the styles to draw with.
func (d *editor) drawToken(cv *canvas.Canvas, inside *layout.Rect, at int, pal *style.Palette) {
	tok := theme.Tokens()[at]
	col := inside.Col + at/tokenColumnRows*editorColumnStride
	row := inside.Row + editorListRow + at%tokenColumnRows
	look := d.tokenLook(at, pal)

	if look.fill != nil {
		cv.Fill(col, row, editorRowCells, 1, *look.fill)
	}

	cv.Fill(col+editorSwatchInset, row, style.SwatchCells, 1, canvas.Style{
		FG: nil, BG: d.draft.Color(tok), Bold: false, Italic: false, Underline: false,
	})
	cv.Text(col+editorTokenInset, row, string(tok), look.name, editorTokenCells)

	value := d.values[tok]
	cv.Text(min(col+editorValueInset, col+editorValueEnd-canvas.Width(value)), row, value, look.value, -1)

	if d.failing(tok) {
		cv.Text(col+editorFailInset, row, style.GlyphFailed, look.fail, 1)
	}

	cv.MarkHover(col, row, editorRowCells, 1, dialog.EditorZone{Control: listControl, Item: at})
}

// tokenLook returns how a token row is drawn.
//
// Parameters:
//   - at: the token's place in design order.
//   - pal: the styles to draw with.
//
// Returns:
//   - tokenLook: the row's styles.
func (d *editor) tokenLook(at int, pal *style.Palette) tokenLook {
	switch {
	case at != d.cursor:
		return tokenLook{
			fill: nil, name: pal.Style(theme.Text, theme.Surface, false),
			value: pal.Style(theme.TextMuted, theme.Surface, false), fail: pal.Style(theme.Error, theme.Surface, false),
		}
	case d.focus.At == listControl:
		return tokenLook{
			fill: &pal.Cursor, name: pal.CursorBold, value: pal.Cursor,
			fail: pal.Style(theme.Error, theme.SelectionBg, false),
		}
	default:
		fill := pal.Style(theme.Text, theme.SurfaceAlt, false)

		return tokenLook{
			fill: &fill, name: pal.Style(theme.Text, theme.SurfaceAlt, true),
			value: pal.Style(theme.TextMuted, theme.SurfaceAlt, false),
			fail:  pal.Style(theme.Error, theme.SurfaceAlt, false),
		}
	}
}

// drawDetail draws the token under the cursor: its name, the hex field of its color, and the R,
// G and B steppers of its channels. A color the terminal sets has no channels, and its steppers
// show no value.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the editor's columns inside its insets, from its top row.
//   - pal: the styles to draw with.
func (d *editor) drawDetail(cv *canvas.Canvas, inside *layout.Rect, pal *style.Palette) {
	row := inside.Row + editorDetailRow
	label := pal.Style(theme.TextMuted, theme.Surface, false)

	cv.Text(inside.Col, row, string(d.token()), label, editorHexField-1)
	form.DrawField(cv, &layout.Rect{Col: inside.Col + editorHexField, Row: row, Width: editorHexCells, Height: 1},
		&form.Field{
			Tag: dialog.EditorZone{Control: hexControl, Item: 0}, Input: &d.hex, Label: string(d.token()),
			Focused: d.focus.At == hexControl, Width: 0, Beside: false,
		}, pal)

	rgb, fixed := d.rgb()

	for i, name := range channelLabels() {
		value := fmt.Sprintf("%*s", channelCells, "")
		if fixed {
			value = fmt.Sprintf("%*d", channelCells, []uint8{rgb.R, rgb.G, rgb.B}[i])
		}

		col := inside.Col + editorStepperInset + i*editorStepperStride

		cv.Text(col, row, name, label, -1)
		drawChannel(cv, col+editorStepperGap, row, &channelSpot{
			value: value, control: redControl + i, focused: d.focus.At == redControl+i,
		}, pal)
	}
}

// drawChannel draws a stepper of a color channel in the Settings view's stepper style. Its value
// shows between the arrows that step it, on the alternate surface. The value is underlined
// while the stepper has focus. A click on an arrow steps the channel, and a click on the value
// focuses the stepper.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the stepper's first column.
//   - row: the row.
//   - spot: the stepper's value, its control and whether it has focus.
//   - pal: the styles to draw with.
func drawChannel(cv *canvas.Canvas, col, row int, spot *channelSpot, pal *style.Palette) {
	arrow, shown := pal.Style(theme.TextMuted, theme.SurfaceAlt, false), pal.Style(theme.Text, theme.SurfaceAlt, false)
	underlined := shown

	underlined.Underline = spot.focused

	start := col

	for _, seg := range []style.Segment{
		{Style: shown, Text: " "},
		{Style: arrow, Text: style.GlyphStepDown},
		{Style: shown, Text: " "},
		{Style: underlined, Text: spot.value},
		{Style: shown, Text: " "},
		{Style: arrow, Text: style.GlyphStepUp},
		{Style: shown, Text: " "},
	} {
		col += cv.Text(col, row, seg.Text, seg.Style, -1)
	}

	cv.Mark(start, row, col-start, 1, dialog.EditorZone{Control: spot.control, Item: 0})
	cv.MarkHover(start, row, style.BorderCells, 1, dialog.EditorZone{Control: spot.control, Item: -1})
	cv.MarkHover(col-style.BorderCells, row, style.BorderCells, 1, dialog.EditorZone{Control: spot.control, Item: 1})
}
