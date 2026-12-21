// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package code

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// DrawAlone draws a code that shows alone. The page to enter it on is on the first line. The code
// is in its box once the service gave it. The status line with the code's countdown and the buttons
// follow.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - look: how the dialog shows, with the method whose code shows.
//   - pal: the styles to draw with.
func (w *Wait) DrawAlone(cv *canvas.Canvas, area *layout.Rect, look *kind.Look, pal *style.Palette) {
	code := look.Method.Code
	rect := box.DrawBox(cv, area, look.Title, look.Width, signindialog.CodeHeight, pal)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets

	signindialog.DrawLinkIntro(cv, &rect, code.Intro, strings.TrimPrefix(code.Link, "https://"),
		signindialog.EnterCopy, pal)

	switch {
	case w.code == "":
		// The service gave no code yet, or the sign-in stopped.
	case code.Padding > 0:
		signindialog.DrawCodeText(cv, &rect, rect.Row+code.LabelRow+1, w.code, code.Padding, pal)
	default:
		signindialog.DrawCode(cv, &rect, rect.Row+code.LabelRow+1, w.code, pal)
	}

	form.DrawStatus(cv, col, rect.Row+code.StatusRow, width, &look.Status, pal)

	buttons := layout.Rect{Col: col, Row: rect.Row + code.StatusRow + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons, look.Left, look.Right, pal)
}

// Draw draws a method that waits on a code under its fields.
//
// It draws an edit's Name and the method's fields. It draws the code's label and box once the
// service gave a code. The status line goes on the row the board puts it, and the buttons below it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box.
//   - look: how the dialog shows, with the method whose code shows.
//   - code: the code the sign-in waits on, or "" before the service gave one.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, rect *layout.Rect, look *kind.Look, code string, pal *style.Palette) {
	col, width := rect.Col+box.Inset, rect.Width-box.Insets
	label := pal.Style(theme.TextMuted, theme.Surface, false)
	shift, wait := look.Offset*form.Stride, look.Method.Code

	if look.Name != nil {
		cv.Text(col, rect.Row+form.Top, form.NameCopy, label, width)
		cv.Mark(col, rect.Row+form.Top, width, 1, dialog.ControlZone{Index: 0})
		form.DrawField(cv, &layout.Rect{Col: col, Row: rect.Row + form.Top + 1, Width: width, Height: 1}, &form.Field{
			Tag: dialog.ControlZone{Index: 0}, Input: look.Name, Label: form.NameCopy, Width: 0,
			Focused: look.Focus == 0, Beside: false,
		}, pal)
	}

	for i, field := range look.Method.Fields {
		row, control := rect.Row+form.Top+shift+i*form.Stride, look.Offset+i

		cv.Text(col, row, field.Label, label, width)
		form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &form.Field{
			Tag: dialog.ControlZone{Index: control}, Input: look.Input(field.Name), Label: field.Label,
			Focused: look.Focus == control, Width: 0, Beside: false,
		}, pal)
	}

	if code != "" {
		cv.Text(col, rect.Row+wait.LabelRow+shift, wait.Label, label, width)
		signindialog.DrawCode(cv, rect, rect.Row+wait.LabelRow+1+shift, code, pal)
	}

	form.DrawStatus(cv, col, rect.Row+wait.StatusRow+shift, width, &look.Status, pal)

	buttons := layout.Rect{
		Col: col, Row: rect.Row + wait.StatusRow + shift + form.StatusToButtons, Width: width, Height: 1,
	}
	form.DrawButtonRow(cv, &buttons, look.Left, look.Right, pal)
}

// Gaps returns the blank rows of a code that shows alone, or of the options its approval offers.
//
// They come in the order a short area leaves them out:
//   - one of the two above the buttons.
//   - the one below the top border.
//   - the one below the page's line.
//   - the other above the buttons.
//   - the rows between the code or the options and the status line.
//   - the one below the buttons.
//
// Parameters:
//   - status: the row of the status line.
//   - above: the first row after the code or the options.
//
// Returns:
//   - []int: the rows, counted from the top border.
func Gaps(status, above int) []int {
	buttons := status + form.StatusToButtons
	gaps := []int{buttons - 1, 1, form.Top + 1, status + 1}

	for row := above; row < status; row++ {
		gaps = append(gaps, row)
	}

	return append(gaps, buttons+1)
}
