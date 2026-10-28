// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// linked takes in the end of the wait: the account linked shows with Done, and a failure says
// why, unless the dialog stopped the wait itself.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command that tells the Settings view of the link, or nil.
func (d *Dialog) linked(msg *linkedMsg) tea.Cmd {
	d.stopWait()

	switch {
	case msg.err == nil:
		d.phase, d.user = donePhase, msg.user
		d.focus = form.Focus{At: 0, Count: 1}
		d.status = form.Status{Text: linkedAsTitleCopy + msg.user, Tone: form.ToneDone}

		if d.link != nil {
			d.link.Forget()
		}

		return func() tea.Msg { return signin.LinkedMsg{} }
	case errors.Is(msg.err, context.Canceled):
		return nil
	case errors.Is(msg.err, lastfm.ErrNotAllowed), errors.Is(msg.err, context.DeadlineExceeded):
		d.status = form.Status{Text: notAllowedCopy, Tone: form.ToneFailed}
	default:
		d.status = status.Failed(msg.err)
	}

	return nil
}

// start starts the sign-in, unless it is in flight or a field is empty. The API account leaves
// its fields for the call, and the fields are wiped.
//
// Returns:
//   - tea.Cmd: the start, which delivers a startedMsg, or nil.
func (d *Dialog) start() tea.Cmd {
	if d.starting {
		return nil
	}

	for _, each := range []struct {
		field *form.Input
		what  string
	}{{&d.apiKey, apiKeyCopy}, {&d.secret, sharedSecretWhatCopy}} {
		if each.field.Empty() {
			d.status = form.Status{Text: status.MissingCopy + each.what, Tone: form.ToneFailed}

			return nil
		}
	}

	key, secret := secrets.New(d.apiKey.Text()), secrets.New(d.secret.Text())
	d.apiKey.Wipe()
	d.secret.Wipe()

	d.starting, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	linker, gen := d.deps.Linker, d.gen

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		link, err := linker.StartLastfm(ctx, key, secret)

		return startedMsg{err: err, link: link, owner: d, gen: gen}
	})
}

// started takes in the token Last.fm gave: the page where the user allows gofi shows, and the
// wait runs under a context of its own that the dialog cancels when it closes. A refused API
// account goes back to the form, whose fields are empty again, to say why.
//
// Parameters:
//   - msg: the outcome of the start.
//
// Returns:
//   - tea.Cmd: the wait, or nil when the start failed.
func (d *Dialog) started(msg *startedMsg) tea.Cmd {
	d.starting = false

	if msg.err != nil {
		d.status = status.Failed(msg.err)
		if errors.Is(msg.err, lastfm.ErrSignIn) {
			d.status.Text = wrongAPIAccountCopy
		}

		d.focus.At = keyControl

		return nil
	}

	ctx, cancel := context.WithCancel(d.deps.Parent)

	d.link, d.cancel, d.phase = msg.link, cancel, waitingPhase
	d.focus = form.Focus{At: copyControl, Count: waitControls}
	d.status = form.Status{Text: signin.WaitingCopy, Tone: form.ToneBusy}

	linker, link, gen := d.deps.Linker, msg.link, d.gen

	return func() tea.Msg {
		user, err := linker.WaitLastfm(ctx, link)

		return linkedMsg{err: err, owner: d, user: user, gen: gen}
	}
}

// stopWait stops the wait for the user.
func (d *Dialog) stopWait() {
	if d.cancel != nil {
		d.cancel()

		d.cancel = nil
	}
}
