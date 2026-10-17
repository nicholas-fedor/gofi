// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// credentials is what the dialog's fields hold, taken for one call.
type credentials struct {
	// password is the account's password.
	password secrets.Secret
	// url is the server address.
	url string
	// user is the account name.
	user string
}

// add starts adding the server, unless an add is in flight or a field is empty. The password
// leaves its field for the call, and the field is wiped.
//
// Returns:
//   - tea.Cmd: the add, which delivers a [signin.ServerAddedMsg], or nil.
func (d *Dialog) add() tea.Cmd {
	filled, ok := d.login()
	if !ok || d.adding {
		return nil
	}

	d.password.Wipe()

	d.adding, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	adder, gen, relink := d.deps.Adder, d.gen, d.relink

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		if relink != "" {
			conn, err := adder.RelinkSubsonic(ctx, relink, filled.url, filled.user, filled.password)

			return signin.ServerAddedMsg{
				Err: err, Conn: conn, Owner: d, Albums: signin.NoCount, Gen: gen, Relinked: true,
			}
		}

		conn, found, err := adder.AddSubsonic(ctx, filled.url, filled.user, filled.password)

		return signin.ServerAddedMsg{Err: err, Conn: conn, Owner: d, Albums: found.Albums, Gen: gen, Relinked: false}
	})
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

	return credentials{url: d.url.Text(), user: d.user.Text(), password: d.password.Secret()}, true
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

	adder, gen := d.deps.Adder, d.gen

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		found, err := adder.TestSubsonic(ctx, filled.url, filled.user, filled.password)

		return testedMsg{err: err, owner: d, login: found, gen: gen}
	})
}

// edit returns what the fields hold, or puts in the status line the first one left empty that
// the edit needs: the name and the address.
//
// Returns:
//   - string: the name.
//   - subsonic.Edit: the address, the user and the password.
//   - bool: whether the name and the address hold something.
func (d *EditDialog) edit() (string, subsonic.Edit, bool) {
	name := strings.TrimSpace(d.name.Text())

	switch {
	case name == "":
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}
	case d.url.Empty():
		d.status = form.Status{Text: status.MissingCopy + "server URL", Tone: form.ToneFailed}
	default:
		return name, subsonic.Edit{Password: d.password.Secret(), URL: d.url.Text(), User: d.user.Text()}, true
	}

	return "", subsonic.Edit{}, false
}

// save starts saving the edit, unless a save is in flight or the name or the address is empty.
// The password leaves its field for the call, and the field is wiped.
//
// Returns:
//   - tea.Cmd: the save, which delivers a [signin.SourceEditedMsg], or nil.
func (d *EditDialog) save() tea.Cmd {
	name, edit, ok := d.edit()
	if !ok || d.saving {
		return nil
	}

	d.password.Wipe()

	d.saving, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

	editor, gen, key := d.deps.Editor, d.gen, d.source

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		conn, err := editor.EditSubsonic(ctx, key, name, &edit)

		return signin.SourceEditedMsg{Err: err, Owner: d, Conn: conn, Gen: gen}
	})
}

// test starts testing the login the edit would save, unless the address is empty or a save is in
// flight. An empty password tests the stored credentials.
//
// Returns:
//   - tea.Cmd: the test, which delivers a testedMsg, or nil.
func (d *EditDialog) test() tea.Cmd {
	_, edit, ok := d.edit()
	if !ok || d.saving {
		return nil
	}

	d.gen++

	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	editor, gen, key := d.deps.Editor, d.gen, d.source

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		login, err := editor.TestSubsonicEdit(ctx, key, &edit)

		return testedMsg{err: err, owner: d, login: login, gen: gen}
	})
}
