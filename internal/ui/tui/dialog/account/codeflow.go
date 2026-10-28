// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"cmp"
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// start starts the shown method's sign-in, which waits on a code, and takes its first step, which
// gives the code, unless a field it needs or an edit's name is empty or one is starting. An edit
// and a sign-in again sign in to the source they name, as the device its credentials are tied
// to.
//
// Returns:
//   - tea.Cmd: the start, which delivers a startedMsg, or nil.
func (d *Dialog) start() tea.Cmd {
	in, ok := d.given()
	if !ok {
		return nil
	}

	if _, named := d.editName(); d.busy || !named {
		return nil
	}

	d.stopWait()

	d.busy, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	accts, gen, key, kind, method := d.deps.Accounts, d.gen, d.key, d.kind.Name, d.shown().Name

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		flow, err := begin(ctx, accts, key, kind, method, in)
		if err != nil {
			return startedMsg{err: err, flow: nil, code: "", expires: 0, owner: d, gen: gen}
		}

		step, err := flow.Next(ctx)
		prompt, ok := step.(signin.Prompt)

		if err != nil || !ok {
			_ = flow.Close()

			return startedMsg{
				err: cmp.Or(err, signin.ErrNeedsUser), flow: nil, code: "", expires: 0, owner: d, gen: gen,
			}
		}

		return startedMsg{err: nil, flow: flow, code: prompt.Code, expires: prompt.Expires, owner: d, gen: gen}
	})
}

// save saves an edit's name and addresses, keeping the stored credentials, unless an address or
// the name is empty, the user changed without a new sign-in, or a call is in flight. The wait for
// a code stops first.
//
// Returns:
//   - tea.Cmd: the edit, which delivers a [signindialog.SourceEditedMsg], or nil.
func (d *Dialog) save() tea.Cmd {
	in := &signin.Inputs{Text: map[string]string{}, Secrets: nil}

	for _, field := range d.shown().Fields {
		if !field.Address {
			continue
		}

		input := d.input(field.Name)
		if input.Empty() {
			d.status = form.Status{Text: status.MissingCopy + field.What, Tone: form.ToneFailed}

			return nil
		}

		in.Text[field.Name] = input.Text()
	}

	if user := d.input(signin.FieldUser); user != nil && user.Text() != d.stored {
		d.status = form.Status{Text: status.NewUserSignsInCopy, Tone: form.ToneFailed}

		return nil
	}

	name, named := d.editName()
	if d.busy || !named || d.mode != modeEdit {
		return nil
	}

	d.stopWait()

	d.busy, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

	accts, gen, key, method := d.deps.Accounts, d.gen, d.key, d.shown().Name

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		conn, err := accts.Edit(ctx, key, name, method, in)

		return signindialog.SourceEditedMsg{Err: err, Owner: d, Conn: conn, Gen: gen}
	})
}

// started takes in a started sign-in: its code shows and waits for approval, or the status line
// says why it did not start.
//
// Parameters:
//   - msg: the outcome of the start.
//
// Returns:
//   - tea.Cmd: the wait, with the countdown's first tick for a code that expires, or nil when the
//     start failed.
func (d *Dialog) started(msg *startedMsg) tea.Cmd {
	d.busy = false

	if msg.err != nil {
		d.status = status.Failed(msg.err)

		return nil
	}

	wait := d.wait(msg.flow, msg.code)
	if msg.expires <= 0 {
		return wait
	}

	d.expires = d.deps.Now().Add(msg.expires)

	return tea.Batch(wait, d.nextTick())
}

// stopWait stops the wait for a code's approval and drops the code. The wait closes the sign-in
// as it ends.
func (d *Dialog) stopWait() {
	d.cancelWait()

	d.flow, d.code, d.expires = nil, "", time.Time{}
}

// cancelWait stops the wait for a code's approval, and keeps the sign-in and its code.
func (d *Dialog) cancelWait() {
	if d.cancel != nil {
		d.cancel()

		d.cancel = nil
	}
}

// wait shows a sign-in's code and waits for its approval, under a context of its own that the
// dialog cancels when it closes, the method changes or an address changes.
//
// Parameters:
//   - flow: the sign-in, past its code.
//   - code: the code to approve.
//
// Returns:
//   - tea.Cmd: the wait, then the add or the sign-in again, which delivers a
//     [signindialog.ServerAddedMsg], or the edit, which delivers a
//     [signindialog.SourceEditedMsg].
func (d *Dialog) wait(flow signin.Flow, code string) tea.Cmd {
	ctx, cancel := context.WithCancel(d.deps.Parent)

	d.flow, d.code, d.cancel = flow, code, cancel
	d.status = form.Status{Text: d.shown().Code.Waiting, Tone: form.ToneBusy}

	if d.shown().Code.Choose != "" {
		return d.waitChoice(ctx, flow)
	}

	accts, gen, key, kind, edit := d.deps.Accounts, d.gen, d.key, d.kind.Name, d.mode == modeEdit
	name := strings.TrimSpace(d.name.Text())

	return func() tea.Msg {
		switch {
		case edit:
			conn, err := accts.EditSignIn(ctx, key, name, flow)

			return signindialog.SourceEditedMsg{Err: err, Owner: d, Conn: conn, Gen: gen}
		case key != "":
			conn, err := accts.SignInAgain(ctx, key, flow)

			return signindialog.ServerAddedMsg{
				Err: err, Conn: conn, Owner: d, Albums: signindialog.NoCount, Gen: gen, Relinked: true,
			}
		default:
			conn, found, err := accts.Add(ctx, kind, flow)

			return signindialog.ServerAddedMsg{
				Err: err, Conn: conn, Owner: d, Albums: found.Albums, Gen: gen, Relinked: false,
			}
		}
	}
}

// dropStart closes the sign-in of a start the dialog no longer waits for, so the code it gave
// waits on nothing.
//
// Parameters:
//   - msg: the outcome the dialog dropped.
func dropStart(msg tea.Msg) {
	if started, ok := msg.(startedMsg); ok && started.flow != nil {
		_ = started.flow.Close()
	}
}

// editName returns the name an edit saves, or puts in the status line that it is empty.
//
// Returns:
//   - string: the name, without its surrounding space, or "" outside an edit.
//   - bool: whether the dialog may go on: outside an edit, or with a name.
func (d *Dialog) editName() (string, bool) {
	if d.mode != modeEdit {
		return "", true
	}

	name := strings.TrimSpace(d.name.Text())
	if name == "" {
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return "", false
	}

	return name, true
}

// given returns what the shown method's fields hold, or puts in the status line the first one
// left empty. A method that waits on a code takes no secret.
//
// Returns:
//   - *signin.Inputs: the fields, by their sign-in names.
//   - bool: whether every field holds something.
func (d *Dialog) given() (*signin.Inputs, bool) {
	in := &signin.Inputs{Text: map[string]string{}, Secrets: nil}

	for _, field := range d.shown().Fields {
		input := d.input(field.Name)
		if input.Empty() {
			d.status = form.Status{Text: status.MissingCopy + field.What, Tone: form.ToneFailed}

			return nil, false
		}

		in.Text[field.Name] = input.Text()
	}

	return in, true
}

// secretGiven reports whether a secret field of the shown method holds something.
//
// Returns:
//   - bool: whether a secret is given.
func (d *Dialog) secretGiven() bool {
	for _, field := range d.shown().Fields {
		if field.Secret && !d.input(field.Name).Empty() {
			return true
		}
	}

	return false
}

// wipe empties the secret fields.
func (d *Dialog) wipe() {
	for i, field := range d.kind.fields() {
		if field.Secret {
			d.inputs[i].Wipe()
		}
	}
}

// begin starts a sign-in with method: to the source with key again, or to a new source of kind
// when key is "".
//
// Parameters:
//   - ctx: bounds the start.
//   - accts: starts the sign-in.
//   - key: the source's key, or "".
//   - kind: the kind.
//   - method: the sign-in method.
//   - in: what the dialog gives.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: the start's failure.
//
//nolint:ireturn // The accounts manager hands out the flow of a sign-in.
func begin(ctx context.Context, accts Accounts, key, kind, method string, in *signin.Inputs) (signin.Flow, error) {
	if key != "" {
		return accts.BeginAgain(ctx, key, method, in) //nolint:wrapcheck // The status line says what failed.
	}

	return accts.Begin(ctx, kind, method, in) //nolint:wrapcheck // The status line says what failed.
}
