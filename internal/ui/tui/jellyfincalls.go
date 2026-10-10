// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/remote"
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
// The password leaves its field for the call, and the field is wiped.
//
// Returns:
//   - tea.Cmd: the login and add, which delivers a serverAddedMsg, or nil.
func (d *jellyfinDialog) login() tea.Cmd {
	for _, each := range []struct {
		field *textField
		what  string
	}{{&d.url, "server URL"}, {&d.user, "username"}, {&d.password, "password"}} {
		if each.field.empty() {
			d.status = flowStatus{text: missingCopy + each.what, tone: toneFailed}

			return nil
		}
	}

	if d.busy {
		return nil
	}

	rawURL, user, password := d.url.text(), d.user.text(), d.password.secret()

	d.password.wipe()

	d.busy, d.gen = true, d.gen+1
	d.status = flowStatus{text: connectingCopy, tone: toneBusy}

	adder, gen, relink := d.adder, d.gen, d.relink

	return d.run(func(ctx context.Context) tea.Msg {
		var (
			conn remote.Connection
			err  error
		)

		if relink != "" {
			conn, err = adder.RelinkJellyfinPassword(ctx, relink, rawURL, user, password)
		} else {
			conn, err = adder.AddJellyfinPassword(ctx, rawURL, user, password)
		}

		return serverAddedMsg{err: err, conn: conn, owner: d, albums: noCount, gen: gen, relinked: relink != ""}
	})
}

// start starts a Quick Connect sign-in, unless the address is empty or one is starting.
//
// Returns:
//   - tea.Cmd: the start, which delivers a jellyfinStartedMsg, or nil.
func (d *jellyfinDialog) start() tea.Cmd {
	if d.url.empty() {
		d.status = flowStatus{text: missingCopy + "server URL", tone: toneFailed}

		return nil
	}

	if d.busy {
		return nil
	}

	d.stopWait()

	d.busy, d.gen = true, d.gen+1
	d.status = flowStatus{text: connectingCopy, tone: toneBusy}

	adder, gen, rawURL := d.adder, d.gen, d.url.text()

	return d.run(func(ctx context.Context) tea.Msg {
		qc, err := adder.StartJellyfin(ctx, rawURL)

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
//   - tea.Cmd: the wait, then the add or the sign-in, which delivers a serverAddedMsg.
func (d *jellyfinDialog) wait(qc *remote.JellyfinQuickConnect) tea.Cmd {
	ctx, cancel := context.WithCancel(d.parent)

	d.qc, d.cancel = qc, cancel
	d.status = flowStatus{text: jellyfinWaitingCopy, tone: toneBusy}

	adder, gen, relink := d.adder, d.gen, d.relink

	return func() tea.Msg {
		var (
			conn remote.Connection
			err  error
		)

		if relink != "" {
			conn, err = adder.RelinkJellyfin(ctx, relink, qc)
		} else {
			conn, err = adder.AddJellyfin(ctx, qc)
		}

		return serverAddedMsg{err: err, conn: conn, owner: d, albums: noCount, gen: gen, relinked: relink != ""}
	}
}
