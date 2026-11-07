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
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// submit starts the dialog's action: an add, a sign-in again or a save, unless one is in flight
// or a field it needs is empty. An edit of a kind whose credentials belong to its user, given no
// secret, saves the address alone. The secrets leave their fields for the call, and the fields
// are wiped.
//
// Returns:
//   - tea.Cmd: the call, which delivers a [signindialog.ServerAddedMsg] or a
//     [signindialog.SourceEditedMsg], or nil.
func (d *Dialog) submit() tea.Cmd {
	if d.mode == modeEdit && d.kind.Decl.UserSignsIn && !d.secretGiven() {
		return d.save()
	}

	in, ok := d.filled()
	if !ok || d.busy {
		return nil
	}

	d.Release()

	d.busy, d.gen = true, d.gen+1

	accts, gen, key, method := d.deps.Accounts, d.gen, d.key, d.shown().Name

	switch d.mode {
	case modeEdit:
		// A kind whose credentials belong to its user signs in again with the secret given.
		d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}
		if d.kind.Decl.UserSignsIn {
			d.status.Text = status.ConnectingCopy
		}

		return d.runEdit(strings.TrimSpace(d.name.Text()), method, in)
	case modeSignIn:
		d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

		return d.deps.Run(func(ctx context.Context) tea.Msg {
			conn, err := signInAgain(ctx, accts, key, method, in)

			return signindialog.ServerAddedMsg{
				Err: err, Conn: conn, Owner: d, Albums: signindialog.NoCount, Gen: gen, Relinked: true,
			}
		})
	default:
		d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

		return d.runAdd(method, in)
	}
}

// rename starts saving the new name of the edit that renames, unless a save is in flight or the
// name is empty. A name that did not change closes the dialog at once.
//
// Returns:
//   - tea.Cmd: the rename, which delivers a [signindialog.SourceRenamedMsg], or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) rename() (tea.Cmd, bool) {
	name := strings.TrimSpace(d.name.Text())

	switch {
	case d.busy:
		return nil, false
	case name == "":
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return nil, false
	case name == d.was:
		return nil, true
	default:
	}

	d.busy, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

	accts, gen, key, label := d.deps.Accounts, d.gen, d.key, d.kind.Decl.Label

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		acct, err := accts.Rename(ctx, key, name)
		if err != nil {
			return signindialog.SourceRenamedMsg{Err: err, Owner: d, Key: key, Name: "", Gen: gen}
		}

		return signindialog.SourceRenamedMsg{Err: nil, Owner: d, Key: key, Name: acct.DisplayName(label), Gen: gen}
	}), false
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

	accts, gen, key, kind, method, edit := d.deps.Accounts, d.gen, d.key, d.kind.Name, d.shown().Name,
		d.mode == modeEdit

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		var (
			found signin.Result
			err   error
		)

		if edit {
			found, err = accts.TestEdit(ctx, key, method, in)
		} else {
			found, err = accts.Test(ctx, kind, method, in)
		}

		return testedMsg{err: err, owner: d, found: found, gen: gen}
	})
}

// runEdit runs the edit of the source the dialog edits under the call's number, which gives the
// source name and signs in again when in gives a secret.
//
// Parameters:
//   - name: the source's new name.
//   - method: the sign-in method.
//   - in: what the edit gives.
//
// Returns:
//   - tea.Cmd: the edit, which delivers a [signindialog.SourceEditedMsg].
func (d *Dialog) runEdit(name, method string, in *signin.Inputs) tea.Cmd {
	accts, gen, key := d.deps.Accounts, d.gen, d.key

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		conn, err := accts.Edit(ctx, key, name, method, in)

		return signindialog.SourceEditedMsg{Err: err, Owner: d, Conn: conn, Gen: gen}
	})
}

// runAdd runs the sign-in to a new source of the dialog's kind under the call's number, and its
// add.
//
// Parameters:
//   - method: the sign-in method.
//   - in: what the sign-in takes.
//
// Returns:
//   - tea.Cmd: the add, which delivers a [signindialog.ServerAddedMsg].
func (d *Dialog) runAdd(method string, in *signin.Inputs) tea.Cmd {
	accts, gen, kind := d.deps.Accounts, d.gen, d.kind.Name

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		conn, found, err := add(ctx, accts, kind, method, in)

		return signindialog.ServerAddedMsg{
			Err: err, Conn: conn, Owner: d, Albums: found.Albums, Gen: gen, Relinked: false,
		}
	})
}

// filled returns what the shown method's fields hold as the sign-in takes them. Or it puts in the
// status line the first field left empty that the dialog needs. An add or a sign-in needs every
// field. An edit needs the name, the fields the kind declares an edit requires, and the kept
// fields of a method the source does not sign in with.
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

	fields := d.shown().Fields
	in := &signin.Inputs{
		Text:        make(map[string]string, len(fields)),
		Secrets:     make(map[string]secrets.Secret, len(fields)),
		SignInAgain: false,
	}

	for _, field := range fields {
		input, rule := d.input(field.Name), d.rule(field.Name)
		if input.Empty() && (!edit || rule.EditRequired || (rule.Kept && !d.keepsStored())) {
			d.status = form.Status{Text: status.MissingCopy + field.What, Tone: form.ToneFailed}

			return nil, false
		}

		if field.Secret {
			in.Secrets[field.Name] = secrets.New(input.Text())
		} else {
			in.Text[field.Name] = input.Text()
		}
	}

	return in, true
}

// add checks that a source of kind may be added, signs in to it and adds it under the name the
// check gives.
//
// Parameters:
//   - ctx: bounds the calls.
//   - accts: signs in and adds the source.
//   - kind: the kind.
//   - method: the sign-in method.
//   - in: the fields.
//
// Returns:
//   - source.Connection: the source's connection.
//   - signin.Result: what the sign-in found.
//   - error: the check's, the start's or the add's failure.
func add(
	ctx context.Context, accts Accounts, kind, method string, in *signin.Inputs,
) (source.Connection, signin.Result, error) {
	name, err := accts.CheckNew(ctx, kind, "")
	if err != nil {
		return source.Connection{}, signin.Result{}, err //nolint:wrapcheck // The status line says what failed.
	}

	flow, err := accts.Begin(ctx, kind, method, in)
	if err != nil {
		return source.Connection{}, signin.Result{}, err //nolint:wrapcheck // The status line says what failed.
	}

	return accts.Add(ctx, kind, name, flow) //nolint:wrapcheck // The status line says what failed.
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
