// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package fields

import (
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

// Layout of a form under a header, from its board, in rows counted from the top border.
const (
	// headerValueRow is the row of the header's value, below its note and a blank row.
	headerValueRow = 3
	// headerFieldsRow is the row of the first label of a form under a header.
	headerFieldsRow = 5
)

// DrawHeader draws the form of a kind with a header: the header's note in text-dim, its value after
// its label, the fields, and the buttons.
//
// The status line shows between the fields and the buttons only while it says something, which
// moves the buttons down.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - header: the kind's header.
//   - look: how the dialog shows.
//   - pal: the styles to draw with.
func (s *Set) DrawHeader(
	cv *canvas.Canvas, area *layout.Rect, header *kind.Header, look *kind.Look, pal *style.Palette,
) {
	buttons := headerButtonsRow(len(look.Fields), &look.Status)
	rect := box.DrawBox(cv, area, look.Title, look.Width, buttons+form.ButtonsToBottom+1, pal)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets
	label := pal.Style(theme.TextMuted, theme.Surface, false)

	cv.Text(col, rect.Row+form.Top, canvas.Fit(header.Note, width), pal.Style(theme.TextDim, theme.Surface, false),
		width)

	lead := cv.Text(col, rect.Row+headerValueRow, header.Label, label, width)
	cv.Text(col+lead, rect.Row+headerValueRow, canvas.Fit(header.Value, max(width-lead, 0)),
		pal.Style(theme.Text, theme.Surface, false), max(width-lead, 0))

	row := rect.Row + headerFieldsRow

	for i, field := range look.Fields {
		shown := form.Field{
			Tag: dialog.ControlZone{Index: i}, Input: s.Input(field.Name), Label: field.Label,
			Focused: look.Focus == i, Width: 0, Beside: false,
		}

		cv.Text(col, row, canvas.Fit(field.Label, width), label, width)
		cv.Mark(col, row, width, 1, shown.Tag)
		form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &shown, pal)

		row += form.Stride
	}

	form.DrawStatus(cv, col, rect.Row+headerStatusRow(len(look.Fields)), width, &look.Status, pal)
	form.DrawButtonRow(cv, &layout.Rect{Col: col, Row: rect.Row + buttons, Width: width, Height: 1},
		look.Left, look.Right, pal)
}

// DrawIntro draws the form of a kind with an intro line: the line that shows the page, then the
// fields, the status line and the buttons at the right, as the link dialogs' boards draw them.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - intro: the kind's intro line.
//   - look: how the dialog shows.
//   - pal: the styles to draw with.
func (s *Set) DrawIntro(
	cv *canvas.Canvas, area *layout.Rect, intro *kind.Intro, look *kind.Look, pal *style.Palette,
) {
	rect := box.DrawBox(cv, area, look.Title, look.Width, signindialog.LinkFormHeight(len(look.Fields)), pal)
	shown := make([]form.Field, 0, len(look.Fields))

	for i, field := range look.Fields {
		control := look.Offset + i

		shown = append(shown, form.Field{
			Tag: dialog.ControlZone{Index: control}, Input: s.Input(field.Name), Label: field.Label,
			Focused: look.Focus == control, Width: 0, Beside: false,
		})
	}

	signindialog.DrawLinkIntro(cv, &rect, intro.Lead, intro.Page, intro.After, pal)
	signindialog.DrawLinkForm(cv, &rect, shown, &look.Status, look.Right, pal)
}

// headerStatusRow returns the row of the status line of a form under a header, below its fields.
//
// Parameters:
//   - fields: how many fields the form shows.
//
// Returns:
//   - int: the row, counted from the top border.
func headerStatusRow(fields int) int {
	return headerFieldsRow + fields*form.Stride
}

// headerButtonsRow returns the row of the buttons of a form under a header: right after the
// status line's row while the status line is blank, and below it and two blank rows while it
// says something.
//
// Parameters:
//   - fields: how many fields the form shows.
//   - line: the status line.
//
// Returns:
//   - int: the row, counted from the top border.
func headerButtonsRow(fields int, line *form.Status) int {
	if line.Tone == form.ToneNone {
		return headerStatusRow(fields) + 1
	}

	return headerStatusRow(fields) + form.StatusToButtons
}

// HeaderGaps returns the blank rows of a form under a header in the order a short area leaves
// them out.
//
// Parameters:
//   - fields: how many fields the form shows.
//   - line: the status line.
//
// Returns:
//   - []int: the rows, counted from the top border.
func HeaderGaps(fields int, line *form.Status) []int {
	return []int{1, headerFieldsRow - 1, headerButtonsRow(fields, line) + 1}
}
