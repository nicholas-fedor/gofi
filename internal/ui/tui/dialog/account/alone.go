// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// tickEvery is how often a code's countdown moves on.
const tickEvery = time.Second

// alone reports whether the shown method's code shows alone, under the line that names the page
// to enter it on, outside an edit.
//
// Returns:
//   - bool: whether it does.
func (d *Dialog) alone() bool {
	code := d.shown().Code

	return code != nil && code.Link != "" && d.mode != modeEdit
}

// drawAlone draws a code that shows alone: the line that names the page to enter it on, the code
// in its box once the service gave it, the status line with the code's countdown, and Copy link
// and Cancel.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) drawAlone(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	code := d.shown().Code
	box := dialog.DrawBox(cv, area, d.title, d.kind.Width, signindialog.CodeHeight, pal)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets
	text := pal.Style(theme.Text, theme.Surface, false)

	link := pal.Style(theme.Accent, theme.Surface, true)

	link.Underline = true

	at := col + cv.Text(col, box.Row+form.Top, signindialog.OpenCopy, text, width)

	at += cv.Text(at, box.Row+form.Top, strings.TrimPrefix(code.Link, "https://"), link, -1)
	cv.Text(at, box.Row+form.Top, signindialog.EnterCopy, text, max(col+width-at, 0))

	if d.code != "" {
		signindialog.DrawCode(cv, &box, box.Row+code.LabelRow+1, d.code, pal)
	}

	shown := d.shownStatus()

	form.DrawStatus(cv, col, box.Row+code.StatusRow, width, &shown, pal)

	buttons := layout.Rect{Col: col, Row: box.Row + code.StatusRow + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons, []form.Button{d.leftButton()},
		[]form.Button{d.button(CancelControl, dialog.CancelCopy, form.ButtonPlain)}, pal)
}

// aloneGaps returns the blank rows of a code that shows alone, or of the options its approval
// offers, in the order a short area leaves them out: one of the two above the buttons, the one
// below the top border, the one below the page's line, the other above the buttons, the rows
// between the code or the options and the status line, and the one below the buttons.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *Dialog) aloneGaps() []int {
	code := d.shown().Code
	status, above := code.StatusRow, code.LabelRow+1+signindialog.CodeRows

	if d.choices != nil {
		status, above = d.choicesStatusRow(), choicesRow+len(d.choices)
	}

	buttons := status + form.StatusToButtons
	gaps := []int{buttons - 1, 1, form.Top + 1, status + 1}

	for row := above; row < status; row++ {
		gaps = append(gaps, row)
	}

	return append(gaps, buttons+1)
}

// shownStatus returns the status line as it shows: while a code that expires waits for approval,
// the waiting line with how long the code stays valid, counted down with the dialog's clock.
//
// Returns:
//   - form.Status: the status line, such as "Waiting for approval · expires in 14:32".
func (d *Dialog) shownStatus() form.Status {
	if d.cancel == nil || d.expires.IsZero() {
		return d.status
	}

	return form.Status{
		Text: d.shown().Code.Waiting + style.Separator + signindialog.ExpiresCopy +
			format.Countdown(d.expires.Sub(d.deps.Now())),
		Tone: form.ToneBusy,
	}
}

// nextTick waits a second before the countdown moves on.
//
// Returns:
//   - tea.Cmd: the tick.
func (d *Dialog) nextTick() tea.Cmd {
	gen := d.gen

	return tea.Tick(tickEvery, func(time.Time) tea.Msg { return tickMsg{owner: d, gen: gen} })
}

// tick moves the countdown on while the code waits for approval, and stops the wait once the
// code expired.
//
// Returns:
//   - tea.Cmd: the next tick, or nil once the code expired or the wait ended.
func (d *Dialog) tick() tea.Cmd {
	if d.cancel == nil {
		return nil
	}

	if !d.expires.IsZero() && !d.deps.Now().Before(d.expires) {
		d.fail(signin.ErrCodeExpired)

		return nil
	}

	return d.nextTick()
}
