// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"cmp"
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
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
//   - tea.Cmd: the start, which delivers a startedMsg, or nil.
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
//   - tea.Cmd: the start, which delivers a startedMsg, or nil.
func (d *Dialog) startWith(method string, in *signin.Inputs) tea.Cmd {
	if _, named := d.editName(); d.busy || !named {
		return nil
	}

	d.pending.Stop()

	d.busy, d.gen = true, d.gen+1
	d.startStatus()

	paste := d.shown().Paste != nil
	accts, gen, key, kindName, target := d.deps.Accounts, d.gen, d.key, d.kind.Name, d.deps.Target

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		var (
			flow signin.Flow
			name string
			err  error
		)

		if target != nil {
			flow, err = target.Begin(ctx, method, in)
		} else {
			flow, name, err = begin(ctx, accts, key, kindName, method, in)
		}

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
func (d *Dialog) started(msg *startedMsg) tea.Cmd {
	d.busy, d.added = false, msg.name

	switch {
	case msg.err != nil && d.deps.Target == nil && accounts.StoreClosed(msg.err):
		return d.handOver(msg.err)
	case msg.err != nil:
		d.status = d.kind.Failures.Word(msg.err)
		d.ownFailed()
		d.pageFailed()

		return nil
	case d.shown().Paste != nil, d.shown().Page != nil:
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
//   - bool: whether every field it needs holds something.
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
// once its start failed, since the start took what the fields held.
func (d *Dialog) pageFailed() {
	if d.shown().Page != nil {
		d.focus.At = d.offset()
	}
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

// add checks that a source of kind may be added, signs in to it and adds it under the name the
// check gives.
//
// Parameters:
//   - ctx: bounds the calls.
//   - accts: signs in and adds the source.
//   - kindName: the kind.
//   - method: the sign-in method.
//   - in: the fields.
//
// Returns:
//   - source.Connection: the source's connection.
//   - signin.Result: what the sign-in found.
//   - error: the check's, the start's or the add's failure.
func add(
	ctx context.Context, accts Accounts, kindName, method string, in *signin.Inputs,
) (source.Connection, signin.Result, error) {
	name, err := accts.CheckNew(ctx, kindName, "")
	if err != nil {
		return source.Connection{}, signin.Result{}, err //nolint:wrapcheck // The status line says what failed.
	}

	flow, err := accts.Begin(ctx, kindName, method, in)
	if err != nil {
		return source.Connection{}, signin.Result{}, err //nolint:wrapcheck // The status line says what failed.
	}

	return accts.Add(ctx, kindName, name, flow) //nolint:wrapcheck // The status line says what failed.
}

// signInAgain signs in to the source with key again.
//
// Parameters:
//   - ctx: bounds the calls.
//   - accts: signs in and stores the new credentials.
//   - key: the source's key.
//   - method: the sign-in method.
//   - in: the fields.
//
// Returns:
//   - source.Connection: the source's new connection.
//   - error: the start's or the sign-in's failure.
func signInAgain(
	ctx context.Context, accts Accounts, key, method string, in *signin.Inputs,
) (source.Connection, error) {
	flow, err := accts.BeginAgain(ctx, key, method, in)
	if err != nil {
		return source.Connection{}, err //nolint:wrapcheck // The status line says what failed.
	}

	return accts.SignInAgain(ctx, key, flow) //nolint:wrapcheck // The status line says what failed.
}

// begin starts a sign-in with method: to the source with key again, or to a new source of kind
// when key is "", once the accounts manager checked that one may be added.
//
// Parameters:
//   - ctx: bounds the start.
//   - accts: starts the sign-in.
//   - key: the source's key, or "".
//   - kindName: the kind.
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
	ctx context.Context, accts Accounts, key, kindName, method string, in *signin.Inputs,
) (signin.Flow, string, error) {
	if key != "" {
		flow, err := accts.BeginAgain(ctx, key, method, in)
		if err != nil {
			return nil, "", err //nolint:wrapcheck // The status line says what failed.
		}

		return flow, "", nil
	}

	name, err := accts.CheckNew(ctx, kindName, "")
	if err != nil {
		return nil, "", err //nolint:wrapcheck // The status line says what failed.
	}

	flow, err := accts.Begin(ctx, kindName, method, in)
	if err != nil {
		return nil, "", err //nolint:wrapcheck // The status line says what failed.
	}

	return flow, name, nil
}
