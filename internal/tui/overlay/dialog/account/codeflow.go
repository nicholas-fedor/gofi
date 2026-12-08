// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/call"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/code"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// start starts the shown method's sign-in, which waits on a code, for the browser or for the user
// on a page. It takes the sign-in's first step, which gives the code or the page. It starts nothing
// when a field it needs or an edit's name is empty, or while one is starting. An edit and a sign-in
// again sign in to the source they name, as the device its credentials are tied to. A form that
// waits for the browser keeps its fields and its status line while the sign-in starts. A method
// that waits for the user on a page hands its secrets over as the sign-in starts, which wipes them.
//
// Returns:
//   - tea.Cmd: the start, which delivers a [call.StartedMsg], or nil.
func (d *Dialog) start() tea.Cmd {
	page := d.shown().Page != nil
	if page && d.busy {
		return nil
	}

	in, ok := d.startInputs()
	if !ok {
		return nil
	}

	if page {
		d.inputs.Wipe()
	}

	return d.startWith(d.shown().Name, in)
}

// startWith starts a sign-in with method that waits on a code or for the browser, with what the
// dialog gives it. As start does, it starts nothing when an edit's name is empty, or while one is
// starting.
//
// Parameters:
//   - method: the sign-in method.
//   - in: what the dialog gives the sign-in.
//
// Returns:
//   - tea.Cmd: the start, which delivers a [call.StartedMsg], or nil.
func (d *Dialog) startWith(method string, in *signin.Inputs) tea.Cmd {
	if _, named := d.editName(); d.busy || !named {
		return nil
	}

	d.pending.Stop()

	d.busy, d.gen = true, d.gen+1
	d.startStatus()

	return d.account().Start(d.gen, method, in)
}

// startStatus puts in the status line what a start reads: the wait for the browser's own line,
// or Connecting… for a code. A form that waits for the browser keeps its line, as its board shows
// none while the sign-in starts.
func (d *Dialog) startStatus() {
	switch {
	case d.paste.Shown():
		d.status = d.paste.Resting(d.pending.Flow())
	case d.shown().Paste == nil:
		d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}
	default:
		// The form keeps its status line.
	}
}

// started takes in a started sign-in. Its code shows and waits for approval, or the wait for the
// browser or for the user on a page shows. The code shows alone, with the focus on Copy link, when
// the kind's own form asked for it. When the sign-in did not start, the status line says why, and a
// method that waits for the user on a page has the focus on its first field again. A closed
// secrets store hands over to the flow that opens it, but over a target.
//
// Parameters:
//   - msg: the outcome of the start.
//
// Returns:
//   - tea.Cmd: the wait, with the countdown's first tick for a code that expires, the ask for the
//     secrets store, or nil when the start failed.
func (d *Dialog) started(msg *call.StartedMsg) tea.Cmd {
	d.needsPaste(msg)

	d.busy, d.added = false, msg.Name

	switch {
	case msg.Err != nil && d.deps.Target == nil && accounts.StoreClosed(msg.Err):
		return d.handOver(msg.Err)
	case msg.Err != nil:
		d.status = d.kind.Failures.Word(msg.Err)
		d.ownFailed()
		d.pageFailed()

		return nil
	case d.shown().Paste != nil, d.shown().Page != nil:
		return d.prompted(msg.Flow, &msg.Prompt)
	default:
	}

	wait := d.wait(msg.Flow, &msg.Prompt)
	if d.own != nil {
		d.focus = form.Focus{At: 0, Count: d.controls()}
	}

	if msg.Prompt.Expires <= 0 {
		return wait
	}

	return tea.Batch(wait, code.NextTick(d, d.gen))
}

// startInputs returns what a start gives the sign-in, or puts in the status line the first field
// left empty. A method that waits on a code gives its fields as text. A new source that waits for
// the browser, and a method that waits for the user on a page, give every field, with their secrets
// as secrets. A sign-in again that waits for the
// browser gives nothing, since the source keeps its app.
//
// Returns:
//   - *signin.Inputs: what the start gives.
//   - bool: whether every field the start needs is filled.
func (d *Dialog) startInputs() (*signin.Inputs, bool) {
	switch {
	case d.shown().Paste == nil && d.shown().Page == nil:
		in, missing := d.inputs.Given(d.shown().Fields)
		if in == nil {
			d.status = form.Status{Text: status.MissingCopy + missing, Tone: form.ToneFailed}

			return nil, false
		}

		return in, true
	case d.key != "":
		return &signin.Inputs{Text: nil, Secrets: nil, SignInAgain: false}, true
	default:
		return d.filled()
	}
}

// pageFailed moves the focus to the first field of a method that waits for the user on a page,
// once its start failed, since the start took what was in the fields.
func (d *Dialog) pageFailed() {
	if d.shown().Page != nil {
		d.focus.At = d.offset()
	}
}

// needsPaste refuses the start of a method that waits for the browser when its first step gives no
// paste to approve it with.
//
// The start's sign-in closes, and the start fails as one that needs the user.
//
// Parameters:
//   - msg: the outcome of the start.
func (d *Dialog) needsPaste(msg *call.StartedMsg) {
	if msg.Err != nil || d.shown().Paste == nil || msg.Prompt.Paste != nil {
		return
	}

	_ = msg.Flow.Close()

	msg.Err, msg.Flow, msg.Prompt, msg.Name = signin.ErrNeedsUser, nil, signin.Prompt{}, ""
}
