// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"cmp"
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// added takes in the end of an add or a sign-in: a success closes the dialog, a wait the dialog
// stopped itself changes nothing, and a failure stops the wait and says why.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - bool: whether the dialog closed.
func (d *Dialog) added(err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, context.Canceled):
		return false
	default:
		d.stopWait()

		d.status = status.Failed(err)

		return false
	}
}

// login starts logging in with the password, unless a field is empty or a login is in flight.
// The password leaves its field for the call, and the field is wiped. An edit with no password
// saves the name and the address, keeping the token.
//
// Returns:
//   - tea.Cmd: the login and add, which delivers a [signindialog.ServerAddedMsg], the edit, which
//     delivers a [signindialog.SourceEditedMsg], or nil.
func (d *Dialog) login() tea.Cmd {
	if d.editing != "" && d.password.Empty() {
		return d.save()
	}

	for _, each := range []struct {
		field *form.Input
		what  string
	}{{&d.url, "server URL"}, {&d.user, "username"}, {&d.password, "password"}} {
		if each.field.Empty() {
			d.status = form.Status{Text: status.MissingCopy + each.what, Tone: form.ToneFailed}

			return nil
		}
	}

	name, named := d.editName()
	if d.busy || !named {
		return nil
	}

	in := &signin.Inputs{
		Text:    map[string]string{signin.FieldURL: d.url.Text(), signin.FieldUser: d.user.Text()},
		Secrets: map[string]secrets.Secret{signin.FieldPassword: secrets.New(d.password.Text())},
	}

	d.password.Wipe()

	d.busy, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	accts, gen, relink, editing := d.deps.Accounts, d.gen, d.relink, d.editing

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		if editing != "" {
			conn, err := accts.Edit(ctx, editing, name, jellyfin.MethodPassword, in)

			return signindialog.SourceEditedMsg{Err: err, Owner: d, Conn: conn, Gen: gen}
		}

		flow, err := begin(ctx, accts, relink, jellyfin.MethodPassword, in)
		if err != nil {
			return signindialog.ServerAddedMsg{
				Err: err, Conn: source.Connection{}, Owner: d, Albums: signindialog.NoCount, Gen: gen,
				Relinked: relink != "",
			}
		}

		return finish(ctx, accts, flow, d, gen, relink)
	})
}

// start starts a Quick Connect sign-in and takes its first step, which gives the code, unless
// the address or an edit's name is empty or one is starting. An edit and a sign-in again sign
// in as the device the server's tokens are tied to.
//
// Returns:
//   - tea.Cmd: the start, which delivers a startedMsg, or nil.
func (d *Dialog) start() tea.Cmd {
	if d.url.Empty() {
		d.status = form.Status{Text: status.MissingCopy + "server URL", Tone: form.ToneFailed}

		return nil
	}

	if _, named := d.editName(); d.busy || !named {
		return nil
	}

	d.stopWait()

	d.busy, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	accts, gen, in, again := d.deps.Accounts, d.gen, urlInputs(d.url.Text()), cmp.Or(d.editing, d.relink)

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		flow, err := begin(ctx, accts, again, jellyfin.MethodQuickConnect, in)
		if err != nil {
			return startedMsg{err: err, flow: nil, code: "", owner: d, gen: gen}
		}

		step, err := flow.Next(ctx)
		prompt, ok := step.(signin.Prompt)

		if err != nil || !ok {
			_ = flow.Close()

			return startedMsg{err: cmp.Or(err, signin.ErrNeedsUser), flow: nil, code: "", owner: d, gen: gen}
		}

		return startedMsg{err: nil, flow: flow, code: prompt.Code, owner: d, gen: gen}
	})
}

// stopWait stops the wait for approval and drops the code. The wait closes the sign-in as it
// ends.
func (d *Dialog) stopWait() {
	if d.cancel != nil {
		d.cancel()

		d.cancel = nil
	}

	d.flow, d.code = nil, ""
}

// wait shows a sign-in's code and waits for its approval, under a context of its own that the
// dialog cancels when it closes or the address changes.
//
// Parameters:
//   - flow: the sign-in, past its code.
//   - code: the code to approve.
//
// Returns:
//   - tea.Cmd: the wait, then the add or the sign-in, which delivers a
//     [signindialog.ServerAddedMsg], or the edit, which delivers a [signindialog.SourceEditedMsg].
func (d *Dialog) wait(flow signin.Flow, code string) tea.Cmd {
	ctx, cancel := context.WithCancel(d.deps.Parent)

	d.flow, d.code, d.cancel = flow, code, cancel
	d.status = form.Status{Text: waitingCopy, Tone: form.ToneBusy}

	accts, gen, relink, editing := d.deps.Accounts, d.gen, d.relink, d.editing
	name, _ := d.editName()

	return func() tea.Msg {
		if editing != "" {
			conn, err := accts.EditSignIn(ctx, editing, name, flow)

			return signindialog.SourceEditedMsg{Err: err, Owner: d, Conn: conn, Gen: gen}
		}

		return finish(ctx, accts, flow, d, gen, relink)
	}
}

// begin starts a sign-in with method: to the server with key again, or to a new server when key
// is "".
//
// Parameters:
//   - ctx: bounds the start.
//   - accts: starts the sign-in.
//   - key: the server's key, or "".
//   - method: the sign-in method.
//   - in: what the dialog gives.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: the start's failure.
//
//nolint:ireturn // The accounts manager hands out the flow of a sign-in.
func begin(ctx context.Context, accts Accounts, key, method string, in *signin.Inputs) (signin.Flow, error) {
	if key != "" {
		return accts.BeginAgain(ctx, key, method, in) //nolint:wrapcheck // The status line says what failed.
	}

	return accts.Begin(ctx, accounts.KindJellyfin, method, in) //nolint:wrapcheck // The status line says what failed.
}

// finish finishes a sign-in begin started: it adds the server, or signs in to the server with
// key again.
//
// Parameters:
//   - ctx: bounds the sign-in's last step.
//   - accts: adds the server or stores the new token.
//   - flow: the sign-in.
//   - owner: the dialog that asked.
//   - gen: the call's number.
//   - key: the server's key, or "" for a new server.
//
// Returns:
//   - signindialog.ServerAddedMsg: the outcome.
func finish(
	ctx context.Context, accts Accounts, flow signin.Flow, owner *Dialog, gen uint64, key string,
) signindialog.ServerAddedMsg {
	if key != "" {
		conn, err := accts.SignInAgain(ctx, key, flow)

		return signindialog.ServerAddedMsg{
			Err: err, Conn: conn, Owner: owner, Albums: signindialog.NoCount, Gen: gen, Relinked: true,
		}
	}

	conn, _, err := accts.Add(ctx, accounts.KindJellyfin, flow)

	return signindialog.ServerAddedMsg{
		Err: err, Conn: conn, Owner: owner, Albums: signindialog.NoCount, Gen: gen, Relinked: false,
	}
}

// urlInputs returns the inputs that give only a server address: a Quick Connect sign-in's, or
// an edit's that keeps the token.
//
// Parameters:
//   - rawURL: the server address.
//
// Returns:
//   - *signin.Inputs: the inputs.
func urlInputs(rawURL string) *signin.Inputs {
	return &signin.Inputs{Text: map[string]string{signin.FieldURL: rawURL}, Secrets: nil}
}
