// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// start starts the shown method's sign-in, which waits on a code or for the browser. It takes the
// sign-in's first step, which gives the code or the page. It starts nothing when a field it needs
// or an edit's name is empty, or while one is starting. An edit and a sign-in again sign in to the
// source they name, as the device its credentials are tied to. A form that waits for the browser
// keeps its fields and its status line while the sign-in starts.
//
// Returns:
//   - tea.Cmd: the start, which delivers a startedMsg, or nil.
func (d *Dialog) start() tea.Cmd {
	in, ok := d.startInputs()
	if !ok {
		return nil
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
//   - tea.Cmd: the start, which delivers a startedMsg, or nil.
func (d *Dialog) startWith(method string, in *signin.Inputs) tea.Cmd {
	if _, named := d.editName(); d.busy || !named {
		return nil
	}

	d.stopWait()

	d.busy, d.gen = true, d.gen+1
	d.startStatus()

	paste := d.shown().Paste != nil
	accts, gen, key, kind := d.deps.Accounts, d.gen, d.key, d.kind.Name

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		flow, name, err := begin(ctx, accts, key, kind, method, in)
		if err != nil {
			return startedMsg{err: err, flow: nil, prompt: signin.Prompt{}, name: "", owner: d, gen: gen}
		}

		step, err := flow.Next(ctx)
		prompt, ok := step.(signin.Prompt)

		if err != nil || !ok || (paste && prompt.Paste == nil) {
			_ = flow.Close()

			return startedMsg{
				err: cmp.Or(err, signin.ErrNeedsUser), flow: nil, prompt: signin.Prompt{}, name: "", owner: d,
				gen: gen,
			}
		}

		return startedMsg{err: nil, flow: flow, prompt: prompt, name: name, owner: d, gen: gen}
	})
}

// startStatus puts in the status line what a start reads: the wait for the browser's own line,
// or Connecting… for a code. A form that waits for the browser keeps its line, as its board shows
// none while the sign-in starts.
func (d *Dialog) startStatus() {
	switch {
	case d.paste.shown:
		d.status = d.pasteResting()
	case d.shown().Paste == nil:
		d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}
	default:
		// The form keeps its status line.
	}
}

// save saves an edit's name and addresses, keeping the stored credentials. The wait for a code
// stops first. It saves nothing while a call is in flight, or when an address or the name is
// empty. Nor does it save when the user changed without a new sign-in.
//
// Returns:
//   - tea.Cmd: the edit, which delivers a [signindialog.SourceEditedMsg], or nil.
func (d *Dialog) save() tea.Cmd {
	in := &signin.Inputs{Text: map[string]string{}, Secrets: nil, SignInAgain: false}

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

	return d.runEdit(name, d.shown().Name, in)
}

// started takes in a started sign-in. Its code shows and waits for approval, or the wait for the
// browser shows. The code shows alone, with the focus on Copy link, when the kind's own form asked
// for it. When the sign-in did not start, the status line says why. A closed secrets store hands
// over to the flow that opens it.
//
// Parameters:
//   - msg: the outcome of the start.
//
// Returns:
//   - tea.Cmd: the wait, with the countdown's first tick for a code that expires, the ask for the
//     secrets store, or nil when the start failed.
func (d *Dialog) started(msg *startedMsg) tea.Cmd {
	d.busy, d.added = false, msg.name

	switch {
	case msg.err != nil && accounts.StoreClosed(msg.err):
		return d.handOver(msg.err)
	case msg.err != nil:
		d.status = d.kind.Word(msg.err)
		d.ownFailed()

		return nil
	case d.shown().Paste != nil:
		return d.prompted(msg.flow, &msg.prompt)
	default:
	}

	wait := d.wait(msg.flow, &msg.prompt)
	if d.own != nil {
		d.focus = form.Focus{At: 0, Count: d.controls()}
	}

	if msg.prompt.Expires <= 0 {
		return wait
	}

	d.expires = d.deps.Now().Add(msg.prompt.Expires)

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

// wait shows a sign-in's code and waits for its approval, under a context of its own. The wait
// lasts as long as the code stays valid, or five minutes when the service names no expiry, and a
// wait that runs out fails as an expired code. The dialog cancels the context when it closes, or
// when the method or an address changes.
//
// Parameters:
//   - flow: the sign-in, past its code.
//   - prompt: the prompt that shows the code to approve.
//
// Returns:
//   - tea.Cmd: the wait, then the add or the sign-in again, which delivers a
//     [signindialog.ServerAddedMsg], or the edit, which delivers a
//     [signindialog.SourceEditedMsg].
func (d *Dialog) wait(flow signin.Flow, prompt *signin.Prompt) tea.Cmd {
	ctx, cancel := context.WithTimeout(d.deps.Parent, signin.ApprovalWait(prompt))

	d.flow, d.code, d.cancel = flow, prompt.Code, cancel
	d.status = form.Status{Text: d.shown().Code.Waiting, Tone: form.ToneBusy}

	if d.shown().Code.Choose != "" {
		return d.waitChoice(ctx, flow)
	}

	return d.finish(ctx, flow)
}

// finish finishes a sign-in once it is approved, as the dialog's mode asks. It adds the source or
// signs in to it again. In an edit it saves the edit with the new sign-in.
//
// Parameters:
//   - ctx: bounds the wait for approval and the call after it.
//   - flow: the sign-in, past its first step.
//
// Returns:
//   - tea.Cmd: the wait, then the add or the sign-in again, which delivers a
//     [signindialog.ServerAddedMsg], or the edit, which delivers a
//     [signindialog.SourceEditedMsg].
func (d *Dialog) finish(ctx context.Context, flow signin.Flow) tea.Cmd {
	accts, gen, key, kind, edit, added := d.deps.Accounts, d.gen, d.key, d.kind.Name, d.mode == modeEdit, d.added
	name := strings.TrimSpace(d.name.Text())

	return func() tea.Msg {
		switch {
		case edit:
			conn, err := accts.EditSignIn(ctx, key, name, flow)

			return signindialog.SourceEditedMsg{Err: expired(ctx, err), Owner: d, Conn: conn, Gen: gen}
		case key != "":
			conn, err := accts.SignInAgain(ctx, key, flow)

			return signindialog.ServerAddedMsg{
				Err: expired(ctx, err), Conn: conn, Owner: d, Albums: signindialog.NoCount, Gen: gen, Relinked: true,
			}
		default:
			conn, found, err := accts.Add(ctx, kind, added, flow)

			return signindialog.ServerAddedMsg{
				Err: expired(ctx, err), Conn: conn, Owner: d, Albums: found.Albums, Gen: gen, Relinked: false,
			}
		}
	}
}

// expired reads the failure of a wait for approval whose time ran out as the expired code it is.
//
// Parameters:
//   - ctx: the wait's context.
//   - err: the failure, or nil.
//
// Returns:
//   - error: err, matching [signin.ErrCodeExpired] when the wait ran out, or nil.
func expired(ctx context.Context, err error) error {
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", signin.ErrCodeExpired, err)
	}

	return err
}

// dropStart closes the sign-in of a start the dialog stopped waiting for, so the code it gave
// waits on nothing and no listener for the browser outlives it.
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

// startInputs returns what a start gives the sign-in, or puts in the status line the first field
// left empty. A method that waits on a code gives its fields as text. A new source that waits for
// the browser gives every field, with its secrets as secrets. A sign-in again that waits for the
// browser gives nothing, since the source keeps its app.
//
// Returns:
//   - *signin.Inputs: what the start gives.
//   - bool: whether every field it needs holds something.
func (d *Dialog) startInputs() (*signin.Inputs, bool) {
	switch {
	case d.shown().Paste == nil:
		return d.given()
	case d.key != "":
		return &signin.Inputs{Text: nil, Secrets: nil, SignInAgain: false}, true
	default:
		return d.filled()
	}
}

// given returns what the shown method's fields hold, or puts in the status line the first one
// left empty. A method that waits on a code takes no secret.
//
// Returns:
//   - *signin.Inputs: the fields, by their sign-in names.
//   - bool: whether every field holds something.
func (d *Dialog) given() (*signin.Inputs, bool) {
	in := &signin.Inputs{Text: map[string]string{}, Secrets: nil, SignInAgain: false}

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
// when key is "", once the accounts manager checked that one may be added.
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
//   - string: the name a new source takes, or "" for one named after its sign-in, or a source
//     signed in to again.
//   - error: the check's or the start's failure.
//
//nolint:ireturn // The accounts manager hands out the flow of a sign-in.
func begin(
	ctx context.Context, accts Accounts, key, kind, method string, in *signin.Inputs,
) (signin.Flow, string, error) {
	if key != "" {
		flow, err := accts.BeginAgain(ctx, key, method, in)
		if err != nil {
			return nil, "", err //nolint:wrapcheck // The status line says what failed.
		}

		return flow, "", nil
	}

	name, err := accts.CheckNew(ctx, kind, "")
	if err != nil {
		return nil, "", err //nolint:wrapcheck // The status line says what failed.
	}

	flow, err := accts.Begin(ctx, kind, method, in)
	if err != nil {
		return nil, "", err //nolint:wrapcheck // The status line says what failed.
	}

	return flow, name, nil
}
