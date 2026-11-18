// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/choose"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/code"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/paste"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// StopStrayStart closes the sign-in of a start whose dialog closed before it landed, so no code
// waits on nothing and no listener for the browser outlives its dialog.
//
// The dialog that started it, while it still shows, takes it in itself.
//
// Parameters:
//   - msg: the message.
//   - open: the dialog that shows, or nil.
//
// Returns:
//   - bool: whether the message was the start of an account dialog.
func StopStrayStart(msg tea.Msg, open dialog.Dialog) bool {
	started, ok := msg.(startedMsg)
	if !ok {
		return false
	}

	if started.flow != nil && (started.owner == nil || open == nil || started.owner != any(open)) {
		_ = started.flow.Close()
	}

	return true
}

// alone reports whether the shown method's code shows alone, under the line that names the page to
// enter it on.
//
// It does outside an edit, or once the service gave the code the kind's own form asked for.
//
// Returns:
//   - bool: whether it does.
func (d *Dialog) alone() bool {
	shown := d.shown().Code

	switch {
	case shown == nil || shown.Link == "":
		return false
	case d.own != nil:
		return d.pending.Flow() != nil
	default:
		return d.mode != modeEdit
	}
}

// wait shows a sign-in's code and waits for its approval, under a context of its own.
//
// The wait lasts as long as the code stays valid, or five minutes when the service names no expiry,
// and a wait that runs out fails as an expired code. The dialog cancels the context when it closes,
// or when the method or an address changes.
//
// Parameters:
//   - flow: the sign-in, past its code.
//   - prompt: the prompt that shows the code to approve.
//
// Returns:
//   - tea.Cmd: the wait, then the add or the sign-in again, which delivers an
//     [ask.ServerAddedMsg], or the edit, which delivers an [ask.SourceEditedMsg].
func (d *Dialog) wait(flow signin.Flow, prompt *signin.Prompt) tea.Cmd {
	ctx := d.pending.Start(flow, prompt)

	d.status = form.Status{Text: d.shown().Code.Waiting, Tone: form.ToneBusy}

	if d.shown().Code.Choose != "" {
		return choose.Wait(ctx, flow, d, d.gen)
	}

	return d.finish(ctx, flow)
}

// finish finishes a sign-in once it is approved, as the dialog's mode asks.
//
// It adds the source or signs in to it again. In an edit it saves the edit with the new sign-in.
// A dialog over a target has the target finish the sign-in.
//
// Parameters:
//   - ctx: bounds the wait for approval and the call after it.
//   - flow: the sign-in, past its first step.
//
// Returns:
//   - tea.Cmd: the wait, then the add or the sign-in again, which delivers an
//     [ask.ServerAddedMsg], the edit, which delivers an [ask.SourceEditedMsg], or the target's
//     finish, which delivers an [Ended].
func (d *Dialog) finish(ctx context.Context, flow signin.Flow) tea.Cmd {
	accts, gen, key, kindName, edit, added := d.deps.Accounts, d.gen, d.key, d.kind.Name, d.mode == modeEdit, d.added
	name := strings.TrimSpace(d.name.Text())

	if target := d.deps.Target; target != nil {
		call := kind.Call{Owner: d, Method: d.shown().Name, Gen: gen}

		return func() tea.Msg { return target.Finish(ctx, call, flow) }
	}

	return func() tea.Msg {
		switch {
		case edit:
			conn, err := accts.EditSignIn(ctx, key, name, flow)

			return ask.SourceEditedMsg{Err: signin.Expired(ctx, err), Owner: d, Conn: conn, Gen: gen}
		case key != "":
			conn, err := accts.SignInAgain(ctx, key, flow)

			return ask.ServerAddedMsg{
				Err: signin.Expired(ctx, err), Conn: conn, Owner: d, Albums: ask.NoCount, Gen: gen, Relinked: true,
			}
		default:
			conn, found, err := accts.Add(ctx, kindName, added, flow)

			return ask.ServerAddedMsg{
				Err: signin.Expired(ctx, err), Conn: conn, Owner: d, Albums: found.Albums, Gen: gen, Relinked: false,
			}
		}
	}
}

// tick moves the countdown on while the code waits for approval, and stops the wait once the
// code expired.
//
// Returns:
//   - tea.Cmd: the next tick, or nil once the code expired or the wait ended.
func (d *Dialog) tick() tea.Cmd {
	if !d.pending.Waiting() {
		return nil
	}

	if d.pending.Expired() {
		d.fail(signin.ErrCodeExpired)

		return nil
	}

	return code.NextTick(d, d.gen)
}

// approved takes in the options the approval offers.
//
// The only one offered is chosen at once. It is the source's own when the dialog signs in to it
// again. Several are listed to choose from.
//
// Parameters:
//   - msg: the outcome of the wait.
//
// Returns:
//   - tea.Cmd: the add, or nil.
func (d *Dialog) approved(msg *choose.ApprovedMsg) tea.Cmd {
	d.pending.Cancel()

	if msg.Err != nil {
		d.fail(msg.Err)

		return nil
	}

	if !d.options.Offer(msg.Choose) {
		return d.choose(0)
	}

	d.focus = form.Focus{At: 0, Count: d.options.Count() + choose.ChoiceButtons}
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	return nil
}

// choose records the option chosen and adds the source with it, or signs in to the source again.
//
// The accounts manager keeps the source once it is reached, even when the dialog closes.
//
// Parameters:
//   - choice: the option's place among the choices.
//
// Returns:
//   - tea.Cmd: the add, which delivers an [ask.ServerAddedMsg], or nil when the choice
//     was refused.
func (d *Dialog) choose(choice int) tea.Cmd {
	err := d.options.Pick(choice)
	if err != nil {
		d.fail(err)

		return nil
	}

	// The add finishes the sign-in and closes it, so the dialog lets go of it.
	accts, flow, gen, key, kindName, added := d.deps.Accounts, d.pending.Take(), d.gen+1, d.key, d.kind.Name, d.added

	d.options.Clear()

	d.busy, d.gen = true, gen
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		var (
			conn source.Connection
			err  error
		)

		if key != "" {
			conn, err = accts.SignInAgain(ctx, key, flow)
		} else {
			conn, _, err = accts.Add(ctx, kindName, added, flow)
		}

		return ask.ServerAddedMsg{
			Err: err, Conn: conn, Owner: d, Albums: ask.NoCount, Gen: gen, Relinked: key != "",
		}
	})
}

// prompted takes in a started sign-in that waits for the browser: the wait shows with the focus
// in the address field, and the wait for approval runs.
//
// Parameters:
//   - flow: the sign-in, past its first step.
//   - prompt: the first step.
//
// Returns:
//   - tea.Cmd: the wait.
func (d *Dialog) prompted(flow signin.Flow, prompt *signin.Prompt) tea.Cmd {
	d.pending.Hold(flow)
	d.paste.Show(prompt)

	d.focus = form.Focus{At: 0, Count: d.controls()}
	d.status = d.paste.Resting(d.pending.Flow())

	return d.waitPaste()
}

// waitPaste waits for the sign-in's approval, by the browser or a paste, and then finishes it.
//
// It runs under a context of its own that the dialog cancels when it closes.
//
// Returns:
//   - tea.Cmd: the wait, which delivers an [ask.ServerAddedMsg].
func (d *Dialog) waitPaste() tea.Cmd {
	ctx := d.pending.Await()

	return d.finish(ctx, d.pending.Flow())
}

// pasted takes in the outcome of a paste.
//
// An approved sign-in reads Adding… while the add runs, which starts again when the wait had ended.
// An address the kind words as one to paste again says so and keeps the wait, and any other failure
// stops the sign-in.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the add, or nil.
func (d *Dialog) pasted(msg *paste.PastedMsg) tea.Cmd {
	d.paste.Traded()

	switch {
	case msg.Err == nil:
		d.status = form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}
		if d.pending.Waiting() {
			return nil
		}

		return d.waitPaste()
	case errors.Is(msg.Err, context.Canceled):
		return nil
	case d.kind.Failures.Keeps(msg.Err):
		d.status = d.kind.Failures.Word(msg.Err)

		return nil
	default:
		d.failed(d.kind.Failures.Word(msg.Err))

		return nil
	}
}

// fail shows why the sign-in stopped, unless the dialog stopped it itself, and drops the sign-in
// and its code.
//
// A kind's own form shows again with the focus on its action.
//
// Parameters:
//   - err: the failure.
func (d *Dialog) fail(err error) {
	if errors.Is(err, context.Canceled) {
		return
	}

	d.closeFlow()
	d.pending.Stop()

	d.options.Clear()

	d.status = status.Failed(err)
	d.ownFailed()
}

// failed stops the sign-in and says why.
//
// A new source that waits for the browser goes back to its form, with its fields kept and the focus
// on its action. A sign-in again that waits for the browser keeps its wait and its sign-in, so a
// paste may still approve it, and so does a wait for the user on a page. Any other dialog stops the
// wait for a code and drops it. A kind's own form shows again with the focus on its action.
//
// Parameters:
//   - line: why the sign-in stopped.
func (d *Dialog) failed(line form.Status) {
	switch {
	case d.pastes() && d.mode == modeAdd:
		d.closeFlow()
		d.pending.Stop()

		d.gen, d.busy = d.gen+1, false
		d.paste.Hide()

		d.focus = form.Focus{At: 0, Count: d.controls()}
		d.focus.At = d.Control(ActionControl)
	case d.paste.Shown():
		d.pending.Cancel()
	default:
		d.pending.Stop()
	}

	d.status = line
	d.ownFailed()
}

// closeFlow closes a sign-in whose options the dialog waits on or offers, since no call holds it to
// close it as the call ends.
//
// It also closes a sign-in that waits for the browser, so its listener stops at once, or for the
// user on a page.
func (d *Dialog) closeFlow() {
	shown := d.shown().Code
	if flow := d.pending.Flow(); flow != nil && (d.waitsOn() || (shown != nil && shown.Choose != "")) {
		_ = flow.Close()
	}
}

// handOver hands a call whose secrets store did not answer, or is locked, to the flow that opens
// the store, which opens the dialog again once it does.
//
// The sign-in stops, and the status line is blank.
//
// Parameters:
//   - err: why the store did not open.
//
// Returns:
//   - tea.Cmd: the ask, which delivers a [SecretsMsg].
func (d *Dialog) handOver(err error) tea.Cmd {
	d.closeFlow()
	d.pending.Stop()

	d.status = form.Status{Text: "", Tone: form.ToneNone}

	msg := SecretsMsg{Err: err, held: nil, src: d.src, Key: d.key, kind: d.kind, mode: d.mode}
	if d.own != nil {
		msg.held = d.own.Held()
	}

	return func() tea.Msg { return msg }
}

// waitsOn reports whether the shown method's sign-in waits for the browser or for the user on a
// page.
//
// Returns:
//   - bool: whether it does.
func (d *Dialog) waitsOn() bool {
	return d.shown().Paste != nil || d.shown().Page != nil
}
