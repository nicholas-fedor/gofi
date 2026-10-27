// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// choicesRow is the row of the first server while the servers show, from the Link Plex board.
const choicesRow = 4

// Gaps returns the dialog's blank rows in the order a short area leaves them out: one of the two
// above the buttons, the one below the top border, the one below the link line, the other above
// the buttons, the rows between the code or the servers and the status line, and the one below
// the buttons.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *Dialog) Gaps() []int {
	status, above := signindialog.CodeStatusRow, signindialog.CodeRow+signindialog.CodeRows

	if d.phase == phaseChoosing {
		status = max(signindialog.CodeStatusRow, choicesRow+len(d.choices)+1)
		above = choicesRow + len(d.choices)
	}

	buttons := status + form.StatusToButtons
	gaps := []int{buttons - 1, 1, form.Top + 1, status + 1}

	for row := above; row < status; row++ {
		gaps = append(gaps, row)
	}

	return append(gaps, buttons+1)
}

// Draw draws the dialog in the middle of area: the line that names the link page, the code in
// its box with the status line and its countdown, and Copy link and Cancel. While the servers
// show, it lists them to choose from, with Cancel and Add source.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	if d.phase == phaseChoosing {
		d.drawChoices(cv, area, pal)

		return
	}

	box := dialog.DrawBox(cv, area, title, signindialog.CodeWidth, signindialog.CodeHeight, pal)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets
	text := pal.Style(theme.Text, theme.Surface, false)

	link := pal.Style(theme.Accent, theme.Surface, true)

	link.Underline = true

	at := col + cv.Text(col, box.Row+form.Top, signindialog.OpenCopy, text, width)

	at += cv.Text(at, box.Row+form.Top, linkCopy, link, -1)
	cv.Text(at, box.Row+form.Top, signindialog.EnterCopy, text, max(col+width-at, 0))

	if d.code != "" && d.phase != phaseFailed {
		signindialog.DrawCode(cv, &box, box.Row+signindialog.CodeRow, d.code, pal)
	}

	status := d.status
	if d.phase == phaseWaiting {
		status = d.waitingStatus()
	}

	form.DrawStatus(cv, col, box.Row+signindialog.CodeStatusRow, width, &status, pal)

	buttons := layout.Rect{
		Col: col, Row: box.Row + signindialog.CodeStatusRow + form.StatusToButtons, Width: width, Height: 1,
	}
	form.DrawButtonRow(cv, &buttons,
		[]form.Button{{
			Tag: dialog.ControlZone{Index: copyControl}, Label: signindialog.CopyLinkCopy, Kind: form.ButtonSecondary,
			Focused: d.focus.At == copyControl,
		}},
		[]form.Button{{
			Tag: dialog.ControlZone{Index: cancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus.At == cancelControl,
		}}, pal)
}

// drawChoices draws the account's servers to choose from, the chosen one marked, with Cancel
// and Add source below.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) drawChoices(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	statusRow := max(signindialog.CodeStatusRow, choicesRow+len(d.choices)+1)
	box := dialog.DrawBox(
		cv, area, title, signindialog.CodeWidth, statusRow+form.StatusToButtons+form.ButtonsToBottom+1, pal,
	)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets

	cv.Text(col, box.Row+form.Top, chooseServerCopy, pal.Style(theme.Text, theme.Surface, false), width)

	for i := range d.choices {
		mark := style.GlyphNotChosen
		if i == d.choice {
			mark = style.GlyphChosen
		}

		paint := pal.Style(theme.Text, theme.Surface, true)

		paint.Underline = d.focus.At == i

		row := box.Row + choicesRow + i
		cv.Text(col, row, mark, pal.Style(theme.Accent, theme.Surface, false), 1)

		name := width - style.BorderCells
		cv.Text(col+style.BorderCells, row, canvas.Fit(d.choices[i], name), paint, name)
		cv.Mark(col, row, width, 1, dialog.ControlZone{Index: i})
	}

	form.DrawStatus(cv, col, box.Row+statusRow, width, &d.status, pal)

	buttons := layout.Rect{Col: col, Row: box.Row + statusRow + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons, nil,
		[]form.Button{
			{
				Tag: dialog.ControlZone{Index: len(d.choices)}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
				Focused: d.focus.At == len(d.choices),
			},
			{
				Tag: dialog.ControlZone{Index: len(d.choices) + 1}, Label: signindialog.AddSourceCopy,
				Kind: form.ButtonPrimary, Focused: d.focus.At == len(d.choices)+1,
			},
		}, pal)
}

// waitingStatus returns the status line while the code waits for approval: how long it stays
// valid, counted down with the dialog's clock, when plex.tv said.
//
// Returns:
//   - form.Status: the status line, such as "Waiting for approval · expires in 14:32".
func (d *Dialog) waitingStatus() form.Status {
	if d.expires.IsZero() {
		return form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}
	}

	return form.Status{
		Text: signindialog.WaitingCopy + style.Separator + signindialog.ExpiresCopy +
			format.Countdown(d.expires.Sub(d.deps.Now())),
		Tone: form.ToneBusy,
	}
}
