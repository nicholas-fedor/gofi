// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// submit starts the dialog's action: an add, a sign-in again or a save, unless one is in flight
// or a field it needs is empty. The secrets leave their fields for the call, and the fields are
// wiped.
//
// Returns:
//   - tea.Cmd: the call, which delivers a [signindialog.ServerAddedMsg] or a
//     [signindialog.SourceEditedMsg], or nil.
func (d *Dialog) submit() tea.Cmd {
	in, ok := d.filled()
	if !ok || d.busy {
		return nil
	}

	d.Release()

	d.busy, d.gen = true, d.gen+1

	accts, gen, key, kind := d.deps.Accounts, d.gen, d.key, d.kind

	if d.mode == modeEdit {
		d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

		name := strings.TrimSpace(d.name.Text())

		return d.deps.Run(func(ctx context.Context) tea.Msg {
			conn, err := accts.Edit(ctx, key, name, kind.Method, in)

			return signindialog.SourceEditedMsg{Err: err, Owner: d, Conn: conn, Gen: gen}
		})
	}

	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		if key != "" {
			conn, err := signInAgain(ctx, accts, key, kind.Method, in)

			return signindialog.ServerAddedMsg{
				Err: err, Conn: conn, Owner: d, Albums: signindialog.NoCount, Gen: gen, Relinked: true,
			}
		}

		conn, found, err := add(ctx, accts, kind, in)

		return signindialog.ServerAddedMsg{
			Err: err, Conn: conn, Owner: d, Albums: found.Albums, Gen: gen, Relinked: false,
		}
	})
}

// test starts testing the login the dialog would make, unless a field it needs is empty or a
// call is in flight. In an edit, empty secrets test the stored ones.
//
// Returns:
//   - tea.Cmd: the test, which delivers a testedMsg, or nil.
func (d *Dialog) test() tea.Cmd {
	in, ok := d.filled()
	if !ok || d.busy {
		return nil
	}

	d.gen++

	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	accts, gen, key, kind, edit := d.deps.Accounts, d.gen, d.key, d.kind, d.mode == modeEdit

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		var (
			found signin.Result
			err   error
		)

		if edit {
			found, err = accts.TestEdit(ctx, key, kind.Method, in)
		} else {
			found, err = accts.Test(ctx, kind.Name, kind.Method, in)
		}

		return testedMsg{err: err, owner: d, found: found, gen: gen}
	})
}

// filled returns what the fields hold as the sign-in takes them, or puts in the status line the
// first field left empty that the dialog needs: every field for an add or a sign-in, and the
// name and the fields an edit requires for an edit.
//
// Returns:
//   - *signin.Inputs: the fields, by their sign-in names.
//   - bool: whether every field the dialog needs holds something.
func (d *Dialog) filled() (*signin.Inputs, bool) {
	edit := d.mode == modeEdit

	if edit && strings.TrimSpace(d.name.Text()) == "" {
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return nil, false
	}

	in := &signin.Inputs{
		Text:    make(map[string]string, len(d.kind.Fields)),
		Secrets: make(map[string]secrets.Secret, len(d.kind.Fields)),
	}

	for i, field := range d.kind.Fields {
		if d.inputs[i].Empty() && (!edit || field.EditRequired) {
			d.status = form.Status{Text: status.MissingCopy + field.What, Tone: form.ToneFailed}

			return nil, false
		}

		if field.Secret {
			in.Secrets[field.Name] = secrets.New(d.inputs[i].Text())
		} else {
			in.Text[field.Name] = d.inputs[i].Text()
		}
	}

	return in, true
}

// add signs in to a new source of kind and adds it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - accts: signs in and adds the source.
//   - kind: the kind.
//   - in: the fields.
//
// Returns:
//   - source.Connection: the source's connection.
//   - signin.Result: what the sign-in found.
//   - error: the start's or the add's failure.
func add(ctx context.Context, accts Accounts, kind Kind, in *signin.Inputs) (source.Connection, signin.Result, error) {
	flow, err := accts.Begin(ctx, kind.Name, kind.Method, in)
	if err != nil {
		return source.Connection{}, signin.Result{}, err //nolint:wrapcheck // The status line says what failed.
	}

	return accts.Add(ctx, kind.Name, flow) //nolint:wrapcheck // The status line says what failed.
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
