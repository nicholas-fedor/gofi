// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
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
	formatLabel = nowplaying.FormatLabel
	// nameLabel labels the theme's name.
	nameLabel = form.NameCopy
	// variantLabel labels the theme's appearance.
	variantLabel = "Variant"
)

// Click focuses the control at a place in the focus order and presses a button, as enter does.
// A click on the field only focuses it.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *themeImportDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= themeControls {
		return nil, false
	}

	d.focus.At = at
	if at == themeFileControl {
		return nil, false
	}

	return d.press()
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out: one of the two
// above the buttons, the one below the top border, the one after the File field, the ones after
// the details and the colors, the other above the buttons, and the one below the buttons.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *themeImportDialog) Gaps() []int {
	// The two rows between the line of the colors changed, below the status line, and the buttons.
	changes := themeStatusRow + 1
	buttons := themeImportHeight - form.ButtonsToBottom - 1

	return []int{
		buttons - 1, 1, form.Top + form.Stride, themeSwatchesRow - 1, themeSwatchesRow + 1, changes + 1, buttons + 1,
	}
}

// Draw draws the dialog in the middle of area: the File field, and once the file is read its
// format, name and variant, its colors, and whether it reads well with the colors the contrast
// policy changed, or else the status line, and Keep original, Cancel and Import & apply.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *themeImportDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, themeImportTitle, themeImportWidth, themeImportHeight, pal)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets
	at := d.focus.At

	cv.Text(col, box.Row+form.Top, themeFileCopy, pal.Style(theme.TextMuted, theme.Surface, false), width)
	form.DrawField(cv, &layout.Rect{Col: col, Row: box.Row + form.Top + 1, Width: width, Height: 1}, &form.Field{
		Tag: dialog.ControlZone{Index: themeFileControl}, Input: &d.file, Label: themeFileCopy,
		Focused: at == themeFileControl,
	}, pal)

	status := d.status
	if d.imported != nil {
		d.drawDetails(cv, &layout.Rect{Col: col, Row: box.Row, Width: width, Height: box.Height}, pal)

		status = readStatus(d.imported)
	}

	form.DrawStatus(cv, col, box.Row+themeStatusRow, width, &status, pal)

	buttons := layout.Rect{Col: col, Row: box.Row + box.Height - form.ButtonsToBottom - 1, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons,
		[]form.Button{{
			Tag: dialog.ControlZone{Index: themeOriginalControl}, Label: keepOriginalCopy, Kind: form.ButtonPlain,
			Focused: at == themeOriginalControl,
		}},
		[]form.Button{
			{
				Tag: dialog.ControlZone{Index: themeCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
				Focused: at == themeCancelControl,
			},
			{
				Tag: dialog.ControlZone{Index: themeImportControl}, Label: importApplyCopy, Kind: form.ButtonPrimary,
				Focused: at == themeImportControl,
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
func (d *themeImportDialog) drawDetails(cv *canvas.Canvas, inside *layout.Rect, pal *style.Palette) {
	label, value := pal.Style(theme.TextMuted, theme.Surface, false), pal.Style(theme.Text, theme.Surface, false)
	room := inside.Width - themeLabelCells
	kept := d.imported.Adjusted

	for i, detail := range []struct {
		label, value string
		bold         bool
	}{
		{label: formatLabel, value: d.imported.Format, bold: false},
		{label: nameLabel, value: kept.Name, bold: true},
		{label: variantLabel, value: kept.Appearance.String(), bold: false},
	} {
		row := inside.Row + themeDetailsRow + i
		paint := value

		paint.Bold = detail.bold

		cv.Text(inside.Col, row, detail.label, label, themeLabelCells)
		cv.Text(inside.Col+themeLabelCells, row, canvas.Fit(detail.value, room), paint, room)
	}

	for i, swatch := range importSwatches(kept) {
		cv.Fill(inside.Col+i*(themeSwatchCells+1), inside.Row+themeSwatchesRow, themeSwatchCells, 1, canvas.Style{
			FG: nil, BG: swatch, Bold: false, Italic: false, Underline: false,
		})
	}

	changes := make([]string, 0, len(d.imported.Adjustments))
	for _, change := range d.imported.Adjustments {
		changes = append(changes, change.String())
	}

	room = inside.Width - themeChangesIndent

	listed := canvas.Fit(strings.Join(changes, style.Separator), room)

	cv.Text(inside.Col+themeChangesIndent, inside.Row+themeStatusRow+1, listed,
		pal.Style(theme.TextDim, theme.Surface, false), room)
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
