// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// errNoPage is returned for a Last.fm sign-in whose first step shows no page to allow gofi on.
var errNoPage = errors.New("the Last.fm sign-in showed no page")

// drop closes the sign-in's flow, which drops the API account, and forgets the page.
func (d *Dialog) drop() {
	if d.flow != nil {
		_ = d.flow.Close()
	}

	d.flow, d.page = nil, ""
}

// linked takes in the end of the wait. The account linked shows with Done. A failure says why,
// unless the dialog stopped the wait itself.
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

		d.drop()

		return func() tea.Msg { return ask.LinkedMsg{} }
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
		account := map[string]secrets.Secret{scrobble.FieldAPIKey: key, scrobble.FieldSharedSecret: secret}

		flow, err := linker.Begin(ctx, scrobble.Lastfm, scrobble.MethodAPIAccount,
			&signin.Inputs{Text: nil, Secrets: account, SignInAgain: false})
		if err != nil {
			return startedMsg{err: err, flow: nil, page: "", owner: d, gen: gen}
		}

		step, err := flow.Next(ctx)

		prompt, ok := step.(signin.Prompt)
		if err == nil && !ok {
			err = fmt.Errorf("%w: %T", errNoPage, step)
		}

		if err != nil {
			_ = flow.Close()

			return startedMsg{err: err, flow: nil, page: "", owner: d, gen: gen}
		}

		return startedMsg{err: nil, flow: flow, page: prompt.URL, owner: d, gen: gen}
	})
}

// started takes in the token Last.fm gave. The page where the user allows gofi shows. The wait
// runs under a context of its own that the dialog cancels when it closes. A refused API account
// goes back to the form to say why, and the form's fields are empty again.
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

	d.flow, d.page, d.cancel, d.phase = msg.flow, msg.page, cancel, waitingPhase
	d.focus = form.Focus{At: copyControl, Count: waitControls}
	d.status = form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}

	linker, flow, gen := d.deps.Linker, msg.flow, d.gen

	return func() tea.Msg {
		user, err := linker.Link(ctx, scrobble.Lastfm, flow)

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
