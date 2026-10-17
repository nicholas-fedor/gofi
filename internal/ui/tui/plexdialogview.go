// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Layout of the Link Plex dialog, from its board.
const (
	// plexWidth is the dialog's width, borders included.
	plexWidth = 56
	// plexHeight is the dialog's height while the code shows, borders included.
	plexHeight = 14
	// plexCodeRow is the row of the top border of the code's box.
	plexCodeRow = 4
	// plexStatusRow is the row of the status line while the code shows.
	plexStatusRow = 8
	// plexChoicesRow is the row of the first server while the servers show.
	plexChoicesRow = 4
)

// Click focuses the control at a place in the focus order and presses it, as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *plexDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= d.focus.Count {
		return nil, false
	}

	d.focus.At = at

	return d.press()
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out: one of the two
// above the buttons, the one below the top border, the one below the link line, the other above
// the buttons, the rows between the code or the servers and the status line, and the one below
// the buttons.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *plexDialog) Gaps() []int {
	status, above := plexStatusRow, plexCodeRow+codeBoxRows

	if d.phase == plexChoosing {
		status = max(plexStatusRow, plexChoicesRow+len(d.choices)+1)
		above = plexChoicesRow + len(d.choices)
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
func (d *plexDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	if d.phase == plexChoosing {
		d.drawChoices(cv, area, pal)

		return
	}

	box := dialog.DrawBox(cv, area, plexTitle, plexWidth, plexHeight, pal)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets
	text := pal.Style(theme.Text, theme.Surface, false)

	link := pal.Style(theme.Accent, theme.Surface, true)

	link.Underline = true

	at := col + cv.Text(col, box.Row+form.Top, plexOpenCopy, text, width)

	at += cv.Text(at, box.Row+form.Top, plexLinkCopy, link, -1)
	cv.Text(at, box.Row+form.Top, plexEnterCopy, text, max(col+width-at, 0))

	if d.link != nil && d.phase != plexFailed {
		drawCodeBox(cv, &box, box.Row+plexCodeRow, d.link.Code(), pal)
	}

	status := d.status
	if d.phase == plexWaiting {
		status = d.waitingStatus()
	}

	form.DrawStatus(cv, col, box.Row+plexStatusRow, width, &status, pal)

	buttons := layout.Rect{Col: col, Row: box.Row + plexStatusRow + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons,
		[]form.Button{{
			Tag: formZone{index: plexCopyControl}, Label: copyLinkCopy, Kind: form.ButtonSecondary,
			Focused: d.focus.At == plexCopyControl,
		}},
		[]form.Button{{
			Tag: formZone{index: plexCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus.At == plexCancelControl,
		}}, pal)
}

// drawChoices draws the account's servers to choose from, the chosen one marked, with Cancel
// and Add source below.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *plexDialog) drawChoices(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	statusRow := max(plexStatusRow, plexChoicesRow+len(d.choices)+1)
	box := dialog.DrawBox(cv, area, plexTitle, plexWidth, statusRow+form.StatusToButtons+form.ButtonsToBottom+1, pal)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets

	cv.Text(col, box.Row+form.Top, chooseServerCopy, pal.Style(theme.Text, theme.Surface, false), width)

	for i := range d.choices {
		mark := style.GlyphNotChosen
		if i == d.choice {
			mark = style.GlyphChosen
		}

		paint := pal.Style(theme.Text, theme.Surface, true)

		paint.Underline = d.focus.At == i

		row := box.Row + plexChoicesRow + i
		cv.Text(col, row, mark, pal.Style(theme.Accent, theme.Surface, false), 1)

		name := width - style.BorderCells
		cv.Text(col+style.BorderCells, row, canvas.Fit(d.choices[i].Name, name), paint, name)
		cv.Mark(col, row, width, 1, formZone{index: i})
	}

	form.DrawStatus(cv, col, box.Row+statusRow, width, &d.status, pal)

	buttons := layout.Rect{Col: col, Row: box.Row + statusRow + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons, nil,
		[]form.Button{
			{
				Tag: formZone{index: len(d.choices)}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
				Focused: d.focus.At == len(d.choices),
			},
			{
				Tag: formZone{index: len(d.choices) + 1}, Label: addSourceCopy, Kind: form.ButtonPrimary,
				Focused: d.focus.At == len(d.choices)+1,
			},
		}, pal)
}

// waitingStatus returns the status line while the code waits for approval: how long it stays
// valid, counted down with the dialog's clock, when plex.tv said.
//
// Returns:
//   - form.Status: the status line, such as "Waiting for approval · expires in 14:32".
func (d *plexDialog) waitingStatus() form.Status {
	if d.expires.IsZero() {
		return form.Status{Text: plexWaitingCopy, Tone: form.ToneBusy}
	}

	return form.Status{
		Text: plexWaitingCopy + style.Separator + plexExpiresCopy + format.Countdown(d.expires.Sub(d.now())),
		Tone: form.ToneBusy,
	}
}
