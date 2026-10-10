// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Layout of the Import theme dialog, from its board.
const (
	// themeImportWidth is the dialog's width, borders included.
	themeImportWidth = 72
	// themeImportHeight is the dialog's height, borders included.
	themeImportHeight = 19
	// themeDetailsRow is the row of the format, the first of the file's details.
	themeDetailsRow = 6
	// themeLabelCells is the width of a detail's label and the gap after it.
	themeLabelCells = 10
	// themeSwatchesRow is the row of the theme's colors.
	themeSwatchesRow = 10
	// themeSwatchCells is the width of one of the theme's colors.
	themeSwatchCells = 4
	// themeStatusRow is the row of the status line.
	themeStatusRow = 12
	// themeChangesIndent is how far the colors changed start from the status mark.
	themeChangesIndent = 2
)

// The labels of the file's details, from the board, which share their words with the Now playing
// view's Format and the Add station dialog's Name.
const (
	// formatLabel labels the file's format.
	formatLabel = nowViewFormatLabel
	// nameLabel labels the theme's name.
	nameLabel = stationNameCopy
	// variantLabel labels the theme's appearance.
	variantLabel = "Variant"
)

// click focuses the control at a place in the focus order and presses a button, as enter does.
// A click on the field only focuses it.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *themeImportDialog) click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= themeControls {
		return nil, false
	}

	d.focus.at = at
	if at == themeFileControl {
		return nil, false
	}

	return d.press()
}

// gaps returns the dialog's blank rows in the order a short area leaves them out: one of the two
// above the buttons, the one below the top border, the one after the File field, the ones after
// the details and the colors, the other above the buttons, and the one below the buttons.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *themeImportDialog) gaps() []int {
	// The two rows between the line of the colors changed, below the status line, and the buttons.
	changes := themeStatusRow + 1
	buttons := themeImportHeight - buttonsToBottom - 1

	return []int{
		buttons - 1, 1, formTop + fieldStride, themeSwatchesRow - 1, themeSwatchesRow + 1, changes + 1, buttons + 1,
	}
}

// draw draws the dialog in the middle of area: the File field, and once the file is read its
// format, name and variant, its colors, and whether it reads well with the colors the contrast
// policy changed, or else the status line, and Keep original, Cancel and Import & apply.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *themeImportDialog) draw(cv *canvas.Canvas, area *rect, pal *palette) {
	box := drawFlowDialog(cv, area, themeImportTitle, themeImportWidth, themeImportHeight, pal)
	col, width := box.col+dialogInset, box.width-dialogInsets
	at := d.focus.at

	cv.Text(col, box.row+formTop, themeFileCopy, pal.style(theme.TextMuted, theme.Surface, false), width)
	drawFormField(cv, &rect{col: col, row: box.row + formTop + 1, width: width, height: 1}, &formField{
		tag: formZone{index: themeFileControl}, field: &d.file, label: themeFileCopy, focused: at == themeFileControl,
	}, pal)

	status := d.status
	if d.imported != nil {
		d.drawDetails(cv, &rect{col: col, row: box.row, width: width, height: box.height}, pal)

		status = readStatus(d.imported)
	}

	drawStatus(cv, col, box.row+themeStatusRow, width, &status, pal)
	drawButtonRow(cv, &rect{col: col, row: box.row + box.height - buttonsToBottom - 1, width: width, height: 1},
		[]button{{
			tag: formZone{index: themeOriginalControl}, label: keepOriginalCopy, kind: buttonPlain,
			focused: at == themeOriginalControl,
		}},
		[]button{
			{
				tag: formZone{index: themeCancelControl}, label: cancelCopy, kind: buttonPlain,
				focused: at == themeCancelControl,
			},
			{
				tag: formZone{index: themeImportControl}, label: importApplyCopy, kind: buttonPrimary,
				focused: at == themeImportControl,
			},
		}, pal)
}

// drawDetails draws the file's format, name and variant, its colors, and the colors the
// contrast policy changed, below the status line.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the dialog's columns inside its insets, from the dialog's top row.
//   - pal: the styles to draw with.
func (d *themeImportDialog) drawDetails(cv *canvas.Canvas, inside *rect, pal *palette) {
	label, value := pal.style(theme.TextMuted, theme.Surface, false), pal.style(theme.Text, theme.Surface, false)
	room := inside.width - themeLabelCells
	kept := d.imported.Adjusted

	for i, detail := range []struct {
		label, value string
		bold         bool
	}{
		{label: formatLabel, value: d.imported.Format, bold: false},
		{label: nameLabel, value: kept.Name, bold: true},
		{label: variantLabel, value: kept.Appearance.String(), bold: false},
	} {
		row := inside.row + themeDetailsRow + i
		style := value

		style.Bold = detail.bold

		cv.Text(inside.col, row, detail.label, label, themeLabelCells)
		cv.Text(inside.col+themeLabelCells, row, canvas.Fit(detail.value, room), style, room)
	}

	for i, swatch := range importSwatches(kept) {
		cv.Fill(inside.col+i*(themeSwatchCells+1), inside.row+themeSwatchesRow, themeSwatchCells, 1, canvas.Style{
			FG: nil, BG: swatch, Bold: false, Italic: false, Underline: false,
		})
	}

	changes := make([]string, 0, len(d.imported.Adjustments))
	for _, change := range d.imported.Adjustments {
		changes = append(changes, change.String())
	}

	room = inside.width - themeChangesIndent

	listed := canvas.Fit(strings.Join(changes, separator), room)

	cv.Text(inside.col+themeChangesIndent, inside.row+themeStatusRow+1, listed,
		pal.style(theme.TextDim, theme.Surface, false), room)
}

// importSwatches returns the colors the dialog shows a theme by, from left to right, as its
// board shows them: the background, the surface and surface-alt, the accent and the second
// accent, success, warning and the text. A color the terminal sets shows as the terminal's.
//
// Parameters:
//   - th: the theme.
//
// Returns:
//   - [][color.Color]: the colors.
func importSwatches(th *theme.Theme) []color.Color {
	tokens := []theme.Token{
		theme.Background, theme.Surface, theme.SurfaceAlt, theme.Accent, theme.AccentAlt, theme.Success,
		theme.Warning, theme.Text,
	}

	swatches := make([]color.Color, 0, len(tokens))
	for _, tok := range tokens {
		swatches = append(swatches, th.Color(tok))
	}

	return swatches
}
