// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"image/color"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Layout of the Import theme dialog, from its board.
const (
	// boxWidth is the dialog's width, borders included.
	boxWidth = 72
	// boxHeight is the dialog's height, borders included.
	boxHeight = 19
	// detailsRow is the row of the format, the first of the file's details.
	detailsRow = 6
	// labelCells is the width of a detail's label and the gap after it.
	labelCells = 10
	// swatchesRow is the row of the theme's colors.
	swatchesRow = 10
	// swatchCells is the width of one of the theme's colors.
	swatchCells = 4
	// statusRow is the row of the status line.
	statusRow = 12
	// changesIndent is how far the colors changed start from the status mark.
	changesIndent = 2
)

// The labels of the file's details, from the board. They share their words with the Now playing
// view's Format and the Add station dialog's Name.
const (
	// formatLabel labels the file's format.
	formatLabel = caption.FormatLabel
	// nameLabel labels the theme's name.
	nameLabel = form.NameCopy
	// variantLabel labels the theme's appearance.
	variantLabel = "Variant"
)

// Draw draws the dialog in the middle of area. It shows the File field. Once the file is read, it
// shows the file's format, name and variant and its colors. It also shows whether the theme reads
// well, with the colors the contrast policy changed. Before then, it shows the status line. Keep
// original, Cancel and Import & apply come last.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *importTheme) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, title, boxWidth, boxHeight, pal)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets
	at := d.focus.At

	cv.Text(col, rect.Row+form.Top, form.FileCopy, pal.Style(theme.TextMuted, theme.Surface, false), width)
	form.DrawField(cv, &layout.Rect{Col: col, Row: rect.Row + form.Top + 1, Width: width, Height: 1}, &form.Field{
		Tag: dialog.ControlZone{Index: fileControl}, Input: &d.file, Label: form.FileCopy,
		Focused: at == fileControl, Width: 0, Beside: false,
	}, pal)

	line := d.status
	if d.imported != nil {
		d.drawDetails(cv, &layout.Rect{Col: col, Row: rect.Row, Width: width, Height: rect.Height}, pal)

		line = readStatus(d.imported)
	}

	form.DrawStatus(cv, col, rect.Row+statusRow, width, &line, pal)

	buttons := layout.Rect{Col: col, Row: rect.Row + rect.Height - form.ButtonsToBottom - 1, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons,
		[]form.Button{{
			Tag: dialog.ControlZone{Index: originalControl}, Label: keepOriginalCopy, Kind: form.ButtonPlain,
			Focused: at == originalControl,
		}},
		[]form.Button{
			{
				Tag: dialog.ControlZone{Index: cancelControl}, Label: box.CancelCopy, Kind: form.ButtonPlain,
				Focused: at == cancelControl,
			},
			{
				Tag: dialog.ControlZone{Index: importControl}, Label: importApplyCopy, Kind: form.ButtonPrimary,
				Focused: at == importControl,
			},
		}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out:
//   - one of the two above the buttons.
//   - the one below the top border.
//   - the one after the File field.
//   - the ones after the details and the colors.
//   - the other above the buttons.
//   - the one below the buttons.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *importTheme) Gaps() []int {
	// The line of the colors changed sits below the status line. Two rows lie between it and the
	// buttons.
	changes := statusRow + 1
	buttons := boxHeight - form.ButtonsToBottom - 1

	return []int{
		buttons - 1, 1, form.Top + form.Stride, swatchesRow - 1, swatchesRow + 1, changes + 1, buttons + 1,
	}
}

// drawDetails draws the file's format, name and variant and its colors. Below the status line,
// it draws the colors the contrast policy changed.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the dialog's columns inside its insets, from the dialog's top row.
//   - pal: the styles to draw with.
func (d *importTheme) drawDetails(cv *canvas.Canvas, inside *layout.Rect, pal *style.Palette) {
	label, value := pal.Style(theme.TextMuted, theme.Surface, false), pal.Style(theme.Text, theme.Surface, false)
	room := inside.Width - labelCells
	kept := d.imported.Adjusted

	for i, detail := range []struct {
		label, value string
		bold         bool
	}{
		{label: formatLabel, value: d.imported.Format, bold: false},
		{label: nameLabel, value: kept.Name, bold: true},
		{label: variantLabel, value: kept.Appearance.String(), bold: false},
	} {
		row := inside.Row + detailsRow + i
		paint := value

		paint.Bold = detail.bold

		cv.Text(inside.Col, row, detail.label, label, labelCells)
		cv.Text(inside.Col+labelCells, row, canvas.Fit(detail.value, room), paint, room)
	}

	for i, swatch := range swatchColors(kept) {
		cv.Fill(inside.Col+i*(swatchCells+1), inside.Row+swatchesRow, swatchCells, 1, canvas.Style{
			FG: nil, BG: swatch, Bold: false, Italic: false, Underline: false,
		})
	}

	changes := make([]string, 0, len(d.imported.Adjustments))
	for _, change := range d.imported.Adjustments {
		changes = append(changes, change.String())
	}

	room = inside.Width - changesIndent

	listed := canvas.Fit(strings.Join(changes, style.Separator), room)

	cv.Text(inside.Col+changesIndent, inside.Row+statusRow+1, listed,
		pal.Style(theme.TextDim, theme.Surface, false), room)
}

// swatchColors returns the colors the dialog shows a theme by, from left to right as its
// board shows them: the background, the surface and surface-alt, the accent and the second
// accent, success, warning and the text. A color the terminal sets shows as the terminal's.
//
// Parameters:
//   - th: the theme.
//
// Returns:
//   - [][color.Color]: the colors.
func swatchColors(th *theme.Theme) []color.Color {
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

// readStatus returns the status line of the file read. A readable theme says how many colors the
// contrast policy changed. A theme that is hard to read says how many pairs stay below the
// policy.
//
// Parameters:
//   - imported: the file read.
//
// Returns:
//   - form.Status: the status line.
func readStatus(imported *importer.Imported) form.Status {
	if n := len(imported.Unmet); n > 0 {
		return status.HardToRead(n)
	}

	if n := len(imported.Adjustments); n > 0 {
		//nolint:misspell // The board spells it so.
		text := status.ReadableCopy + style.Separator + format.Count(n, "colour", "colours") + adjustedCopy

		return form.Status{Text: text, Tone: form.ToneDone}
	}

	return form.Status{Text: status.ReadableCopy, Tone: form.ToneDone}
}
