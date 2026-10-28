// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// credentials is what the dialog's fields hold, taken for one call, as a password sign-in takes
// them.
type credentials struct {
	// password is the account's password.
	password secrets.Secret
	// url is the server address.
	url string
	// user is the account name.
	user string
}

// inputs returns the fields as a password sign-in takes them.
//
// Returns:
//   - *signin.Inputs: the inputs.
func (c credentials) inputs() *signin.Inputs {
	return &signin.Inputs{
		Text:    map[string]string{signin.FieldURL: c.url, signin.FieldUser: c.user},
		Secrets: map[string]secrets.Secret{signin.FieldPassword: c.password},
	}
}

// add starts adding the server, unless an add is in flight or a field is empty. The password
// leaves its field for the call, and the field is wiped.
//
// Returns:
//   - tea.Cmd: the add, which delivers a [signindialog.ServerAddedMsg], or nil.
func (d *Dialog) add() tea.Cmd {
	filled, ok := d.login()
	if !ok || d.adding {
		return nil
	}

	d.password.Wipe()

	d.adding, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	accts, gen, relink := d.deps.Accounts, d.gen, d.relink

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		if relink != "" {
			conn, err := signInAgain(ctx, accts, relink, filled.inputs())

			return signindialog.ServerAddedMsg{
				Err: err, Conn: conn, Owner: d, Albums: signindialog.NoCount, Gen: gen, Relinked: true,
			}
		}

		conn, found, err := add(ctx, accts, filled.inputs())

		return signindialog.ServerAddedMsg{
			Err: err, Conn: conn, Owner: d, Albums: found.Albums, Gen: gen, Relinked: false,
		}
	})
}

// add signs in to a new Subsonic server with a password and adds it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - accts: signs in and adds the server.
//   - in: the address, the user and the password.
//
// Returns:
//   - source.Connection: the server's connection.
//   - signin.Result: what the sign-in found.
//   - error: the start's or the add's failure.
func add(ctx context.Context, accts Accounts, in *signin.Inputs) (source.Connection, signin.Result, error) {
	flow, err := accts.Begin(ctx, accounts.KindSubsonic, subsonic.MethodPassword, in)
	if err != nil {
		return source.Connection{}, signin.Result{}, err //nolint:wrapcheck // The status line says what failed.
	}

	return accts.Add(ctx, accounts.KindSubsonic, flow) //nolint:wrapcheck // The status line says what failed.
}

// signInAgain signs in to the Subsonic server with key again with a password.
//
// Parameters:
//   - ctx: bounds the calls.
//   - accts: signs in and stores the new credentials.
//   - key: the server's key.
//   - in: the address, the user and the password.
//
// Returns:
//   - source.Connection: the server's new connection.
//   - error: the start's or the sign-in's failure.
func signInAgain(ctx context.Context, accts Accounts, key string, in *signin.Inputs) (source.Connection, error) {
	flow, err := accts.BeginAgain(ctx, key, subsonic.MethodPassword, in)
	if err != nil {
		return source.Connection{}, err //nolint:wrapcheck // The status line says what failed.
	}

	return accts.SignInAgain(ctx, key, flow) //nolint:wrapcheck // The status line says what failed.
}

// login returns what the fields hold, or puts in the status line the first field left empty.
//
// Returns:
//   - credentials: the address, user and password.
//   - bool: whether every field holds something.
func (d *Dialog) login() (credentials, bool) {
	for _, each := range []struct {
		field *form.Input
		what  string
	}{{&d.url, "server URL"}, {&d.user, "username"}, {&d.password, "password"}} {
		if each.field.Empty() {
			d.status = form.Status{Text: status.MissingCopy + each.what, Tone: form.ToneFailed}

			return credentials{}, false
		}
	}

	return credentials{url: d.url.Text(), user: d.user.Text(), password: secrets.New(d.password.Text())}, true
}

// test starts testing the login, unless a field is empty or an add is in flight.
//
// Returns:
//   - tea.Cmd: the test, which delivers a testedMsg, or nil.
func (d *Dialog) test() tea.Cmd {
	filled, ok := d.login()
	if !ok || d.adding {
		return nil
	}

	d.gen++

	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	accts, gen := d.deps.Accounts, d.gen

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		found, err := accts.Test(ctx, accounts.KindSubsonic, subsonic.MethodPassword, filled.inputs())

		return testedMsg{err: err, owner: d, found: found, gen: gen}
	})
}

// edit returns what the fields hold, or puts in the status line the first one left empty that
// the edit needs: the name and the address. An empty password keeps the stored credentials.
//
// Returns:
//   - string: the name.
//   - credentials: the address, the user and the password.
//   - bool: whether the name and the address hold something.
func (d *EditDialog) edit() (string, credentials, bool) {
	name := strings.TrimSpace(d.name.Text())

	switch {
	case name == "":
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}
	case d.url.Empty():
		d.status = form.Status{Text: status.MissingCopy + "server URL", Tone: form.ToneFailed}
	default:
		return name, credentials{url: d.url.Text(), user: d.user.Text(), password: secrets.New(d.password.Text())}, true
	}

	return "", credentials{}, false
}

// save starts saving the edit, unless a save is in flight or the name or the address is empty.
// The password leaves its field for the call, and the field is wiped.
//
// Returns:
//   - tea.Cmd: the save, which delivers a [signindialog.SourceEditedMsg], or nil.
func (d *EditDialog) save() tea.Cmd {
	name, filled, ok := d.edit()
	if !ok || d.saving {
		return nil
	}

	d.password.Wipe()

	d.saving, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

	accts, gen, key := d.deps.Accounts, d.gen, d.source

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		conn, err := accts.Edit(ctx, key, name, subsonic.MethodPassword, filled.inputs())

		return signindialog.SourceEditedMsg{Err: err, Owner: d, Conn: conn, Gen: gen}
	})
}

// test starts testing the login the edit would save, unless the address is empty or a save is in
// flight. An empty password tests the stored credentials.
//
// Returns:
//   - tea.Cmd: the test, which delivers a testedMsg, or nil.
func (d *EditDialog) test() tea.Cmd {
	_, filled, ok := d.edit()
	if !ok || d.saving {
		return nil
	}

	d.gen++

	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	accts, gen, key := d.deps.Accounts, d.gen, d.source

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		found, err := accts.TestEdit(ctx, key, subsonic.MethodPassword, filled.inputs())

		return testedMsg{err: err, owner: d, found: found, gen: gen}
	})
}
