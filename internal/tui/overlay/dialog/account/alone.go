// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// tickEvery is how often a code's countdown moves on.
const tickEvery = time.Second

// alone reports whether the shown method's code shows alone, under the line that names the page
// to enter it on. It does outside an edit, or once the service gave the code the kind's own form
// asked for.
//
// Returns:
//   - bool: whether it does.
func (d *Dialog) alone() bool {
	code := d.shown().Code

	switch {
	case code == nil || code.Link == "":
		return false
	case d.own != nil:
		return d.flow != nil
	default:
		return d.mode != modeEdit
	}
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
	rect := box.DrawBox(cv, area, d.title, d.kind.Width, signindialog.CodeHeight, pal)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets

	signindialog.DrawLinkIntro(cv, &rect, code.Intro, strings.TrimPrefix(code.Link, "https://"),
		signindialog.EnterCopy, pal)

	switch {
	case d.code == "":
		// The service gave no code yet, or the sign-in stopped.
	case code.Padding > 0:
		signindialog.DrawCodeText(cv, &rect, rect.Row+code.LabelRow+1, d.code, code.Padding, pal)
	default:
		signindialog.DrawCode(cv, &rect, rect.Row+code.LabelRow+1, d.code, pal)
	}

	shown := d.shownStatus()

	form.DrawStatus(cv, col, rect.Row+code.StatusRow, width, &shown, pal)

	buttons := layout.Rect{Col: col, Row: rect.Row + code.StatusRow + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons, d.leftButtons(), d.rightButtons(), pal)
}

// aloneGaps returns the blank rows of a code that shows alone, or of the options its approval
// offers. They come in the order a short area leaves them out:
//   - one of the two above the buttons.
//   - the one below the top border.
//   - the one below the page's line.
//   - the other above the buttons.
//   - the rows between the code or the options and the status line.
//   - the one below the buttons.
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

// shownStatus returns the status line as it shows. While a code that expires waits for approval,
// it is the waiting line with how long the code stays valid. The dialog's clock counts that time
// down.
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
