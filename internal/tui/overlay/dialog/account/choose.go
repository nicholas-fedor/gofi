// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Layout of the options an approval offers, from the Link Plex board.
const (
	// choicesRow is the row of the first option, counted from the dialog's top border.
	choicesRow = 4
	// choiceButtons is how many buttons follow the options: Cancel and Add source.
	choiceButtons = 2
)

// waitChoice waits for the approval of a code whose approval offers options to choose from.
//
// Parameters:
//   - ctx: the wait's context, which the dialog cancels.
//   - flow: the sign-in, past its code.
//
// Returns:
//   - tea.Cmd: the wait, which delivers an approvedMsg.
func (d *Dialog) waitChoice(ctx context.Context, flow signin.Flow) tea.Cmd {
	gen := d.gen

	return func() tea.Msg {
		step, err := flow.Next(ctx)
		choose, ok := step.(signin.Choose)

		if err == nil && !ok {
			err = signin.ErrNeedsUser
		}

		return approvedMsg{err: expired(ctx, err), owner: d, choose: choose, gen: gen}
	}
}

// approved takes in the options the approval offers. The only one offered is chosen at once. It
// is the source's own when the dialog signs in to it again. Several are listed to choose from.
//
// Parameters:
//   - msg: the outcome of the wait.
//
// Returns:
//   - tea.Cmd: the add, or nil.
func (d *Dialog) approved(msg *approvedMsg) tea.Cmd {
	d.cancelWait()

	if msg.err != nil {
		d.fail(msg.err)

		return nil
	}

	d.pick = msg.choose.Pick

	if len(msg.choose.Options) == 1 {
		return d.choose(0)
	}

	d.choices, d.choice = msg.choose.Options, 0
	d.focus = form.Focus{At: 0, Count: len(msg.choose.Options) + choiceButtons}
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	return nil
}

// choose records the option chosen and adds the source with it, or signs in to the source again.
// The accounts manager keeps the source once it is reached, even when the dialog closes.
//
// Parameters:
//   - choice: the option's place among the choices.
//
// Returns:
//   - tea.Cmd: the add, which delivers a [signindialog.ServerAddedMsg], or nil when the choice
//     was refused.
func (d *Dialog) choose(choice int) tea.Cmd {
	err := d.pick(choice)
	if err != nil {
		d.fail(err)

		return nil
	}

	// The add finishes the sign-in and closes it, so the dialog lets go of it.
	accts, flow, gen, key, kind, added := d.deps.Accounts, d.flow, d.gen+1, d.key, d.kind.Name, d.added

	d.choices, d.pick, d.flow, d.busy, d.gen = nil, nil, nil, true, gen
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		var (
			conn source.Connection
			err  error
		)

		if key != "" {
			conn, err = accts.SignInAgain(ctx, key, flow)
		} else {
			conn, _, err = accts.Add(ctx, kind, added, flow)
		}

		return signindialog.ServerAddedMsg{
			Err: err, Conn: conn, Owner: d, Albums: signindialog.NoCount, Gen: gen, Relinked: key != "",
		}
	})
}

// fail shows why the sign-in stopped, unless the dialog stopped it itself, and drops the
// sign-in and its code. A kind's own form shows again with the focus on its action.
//
// Parameters:
//   - err: the failure.
func (d *Dialog) fail(err error) {
	if errors.Is(err, context.Canceled) {
		return
	}

	d.closeFlow()
	d.stopWait()

	d.choices, d.pick = nil, nil
	d.status = status.Failed(err)
	d.ownFailed()
}

// closeFlow closes a sign-in whose options the dialog waits on or offers, since no call holds it
// to close it as the call ends. It also closes a sign-in that waits for the browser, so its
// listener stops at once.
func (d *Dialog) closeFlow() {
	code := d.shown().Code
	if d.flow != nil && (d.shown().Paste != nil || (code != nil && code.Choose != "")) {
		_ = d.flow.Close()
	}
}

// chooseKey handles a key press while the options show. The focus keys choose the option they
// reach. Enter presses the control in focus, and esc closes the dialog.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the add, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) chooseKey(key string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.choosePress()
	case d.focus.Move(key):
		if d.focus.At < len(d.choices) {
			d.choice = d.focus.At
		}

		return nil, false
	default:
		return nil, false
	}
}

// choosePress presses the control in focus while the options show: an option or Add source adds
// the option chosen, and Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the add, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) choosePress() (tea.Cmd, bool) {
	switch at := d.focus.At; {
	case at < len(d.choices):
		d.choice = at

		return d.choose(d.choice), false
	case at == len(d.choices):
		return nil, true
	default:
		return d.choose(d.choice), false
	}
}

// drawChoices draws the options to choose from, the chosen one marked, with Cancel and Add source
// below.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) drawChoices(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	statusRow := d.choicesStatusRow()
	rect := box.DrawBox(
		cv, area, d.title, d.kind.Width, statusRow+form.StatusToButtons+form.ButtonsToBottom+1, pal,
	)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets

	cv.Text(col, rect.Row+form.Top, d.shown().Code.Choose, pal.Style(theme.Text, theme.Surface, false), width)

	for i := range d.choices {
		mark := style.GlyphNotChosen
		if i == d.choice {
			mark = style.GlyphChosen
		}

		paint := pal.Style(theme.Text, theme.Surface, true)

		paint.Underline = d.focus.At == i

		row := rect.Row + choicesRow + i
		cv.Text(col, row, mark, pal.Style(theme.Accent, theme.Surface, false), 1)

		name := width - style.BorderCells
		cv.Text(col+style.BorderCells, row, canvas.Fit(d.choices[i], name), paint, name)
		cv.Mark(col, row, width, 1, dialog.ControlZone{Index: i})
	}

	form.DrawStatus(cv, col, rect.Row+statusRow, width, &d.status, pal)

	buttons := layout.Rect{Col: col, Row: rect.Row + statusRow + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons, nil,
		[]form.Button{
			{
				Tag: dialog.ControlZone{Index: len(d.choices)}, Label: box.CancelCopy, Kind: form.ButtonPlain,
				Focused: d.focus.At == len(d.choices),
			},
			{
				Tag: dialog.ControlZone{Index: len(d.choices) + 1}, Label: caption.AddSourceLabel,
				Kind: form.ButtonPrimary, Focused: d.focus.At == len(d.choices)+1,
			},
		}, pal)
}

// choicesStatusRow returns the row of the status line while the options show: the code's, or
// the row after the options when they reach it.
//
// Returns:
//   - int: the row, counted from the dialog's top border.
func (d *Dialog) choicesStatusRow() int {
	return max(d.shown().Code.StatusRow, choicesRow+len(d.choices)+1)
}
