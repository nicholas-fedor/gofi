// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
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
func (d *jellyfinDialog) added(err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, context.Canceled):
		return false
	default:
		d.stopWait()

		d.status = failedStatus(err)

		return false
	}
}

// login starts logging in with the password, unless a field is empty or a login is in flight.
// The password leaves its field for the call, and the field is wiped. An edit with no password
// saves the name and the address, keeping the token.
//
// Returns:
//   - tea.Cmd: the login and add, which delivers a serverAddedMsg, the edit, which delivers a
//     sourceEditedMsg, or nil.
func (d *jellyfinDialog) login() tea.Cmd {
	if d.editing != "" && d.password.Empty() {
		return d.save()
	}

	for _, each := range []struct {
		field *form.Input
		what  string
	}{{&d.url, "server URL"}, {&d.user, "username"}, {&d.password, "password"}} {
		if each.field.Empty() {
			d.status = form.Status{Text: missingCopy + each.what, Tone: form.ToneFailed}

			return nil
		}
	}

	name, named := d.editName()
	if d.busy || !named {
		return nil
	}

	rawURL, user, password := d.url.Text(), d.user.Text(), d.password.Secret()

	d.password.Wipe()

	d.busy, d.gen = true, d.gen+1
	d.status = form.Status{Text: connectingCopy, Tone: form.ToneBusy}

	adder, editor, gen, relink, editing := d.adder, d.editor, d.gen, d.relink, d.editing

	return d.run(func(ctx context.Context) tea.Msg {
		var (
			conn accounts.Connection
			err  error
		)

		switch {
		case editing != "":
			conn, err = editor.EditJellyfinPassword(ctx, editing, name, rawURL, user, password)

			return sourceEditedMsg{err: err, owner: d, conn: conn, gen: gen}
		case relink != "":
			conn, err = adder.RelinkJellyfinPassword(ctx, relink, rawURL, user, password)
		default:
			conn, err = adder.AddJellyfinPassword(ctx, rawURL, user, password)
		}

		return serverAddedMsg{err: err, conn: conn, owner: d, albums: noCount, gen: gen, relinked: relink != ""}
	})
}

// start starts a Quick Connect sign-in, unless the address or an edit's name is empty or one is
// starting. An edit signs in as the device the server's tokens are tied to.
//
// Returns:
//   - tea.Cmd: the start, which delivers a jellyfinStartedMsg, or nil.
func (d *jellyfinDialog) start() tea.Cmd {
	if d.url.Empty() {
		d.status = form.Status{Text: missingCopy + "server URL", Tone: form.ToneFailed}

		return nil
	}

	if _, named := d.editName(); d.busy || !named {
		return nil
	}

	d.stopWait()

	d.busy, d.gen = true, d.gen+1
	d.status = form.Status{Text: connectingCopy, Tone: form.ToneBusy}

	adder, editor, gen, rawURL, editing := d.adder, d.editor, d.gen, d.url.Text(), d.editing

	return d.run(func(ctx context.Context) tea.Msg {
		var (
			qc  *jellyfin.QuickConnect
			err error
		)

		if editing != "" {
			qc, err = editor.StartJellyfinEdit(ctx, editing, rawURL)
		} else {
			qc, err = adder.StartJellyfin(ctx, rawURL)
		}

		return jellyfinStartedMsg{err: err, qc: qc, owner: d, gen: gen}
	})
}

// stopWait stops the wait for approval and drops the code.
func (d *jellyfinDialog) stopWait() {
	if d.cancel != nil {
		d.cancel()

		d.cancel = nil
	}

	d.qc = nil
}

// wait shows a sign-in's code and waits for its approval, under a context of its own that the
// dialog cancels when it closes or the address changes.
//
// Parameters:
//   - qc: the sign-in.
//
// Returns:
//   - tea.Cmd: the wait, then the add or the sign-in, which delivers a serverAddedMsg, or the
//     edit, which delivers a sourceEditedMsg.
func (d *jellyfinDialog) wait(qc *jellyfin.QuickConnect) tea.Cmd {
	ctx, cancel := context.WithCancel(d.parent)

	d.qc, d.cancel = qc, cancel
	d.status = form.Status{Text: jellyfinWaitingCopy, Tone: form.ToneBusy}

	adder, editor, gen, relink, editing := d.adder, d.editor, d.gen, d.relink, d.editing
	name, _ := d.editName()

	return func() tea.Msg {
		var (
			conn accounts.Connection
			err  error
		)

		switch {
		case editing != "":
			conn, err = editor.EditJellyfinQuick(ctx, editing, name, qc)

			return sourceEditedMsg{err: err, owner: d, conn: conn, gen: gen}
		case relink != "":
			conn, err = adder.RelinkJellyfin(ctx, relink, qc)
		default:
			conn, err = adder.AddJellyfin(ctx, qc)
		}

		return serverAddedMsg{err: err, conn: conn, owner: d, albums: noCount, gen: gen, relinked: relink != ""}
	}
}
