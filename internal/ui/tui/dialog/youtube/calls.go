// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Timing and links of the Add YouTube dialog's calls.
const (
	// tickEvery is how often the countdown of the code moves on.
	tickEvery = time.Second
	// httpsScheme starts Google's device page, which the dialog shows without it.
	httpsScheme = "https://"
)

// Open returns what the dialog starts as it opens: the check of yt-dlp and the search for the
// browsers on this computer for a new source or an edit, with the read of the client ID an
// edited source keeps, and the new sign-in for a source signed in to again.
//
// Returns:
//   - tea.Cmd: the check, the search and the read, which deliver a probedMsg, a
//     browsersMsg and a clientMsg, or the start, which delivers a
//     startedMsg.
func (d *Dialog) Open() tea.Cmd {
	accts, tools, gen, key := d.deps.Accounts, d.deps.Tools, d.gen, d.relink

	if key != "" {
		return d.deps.Run(func(ctx context.Context) tea.Msg {
			flow, err := accts.BeginAgain(ctx, key, youtube.MethodGoogle, &signin.Inputs{Text: nil, Secrets: nil})

			return startOutcome(ctx, d, gen, flow, err)
		})
	}

	return tea.Batch(d.deps.Run(func(ctx context.Context) tea.Msg {
		return probedMsg{owner: d, tools: tools.Probe(ctx)}
	}), d.deps.Run(func(ctx context.Context) tea.Msg {
		found, err := tools.Browsers(ctx)

		return browsersMsg{err: err, owner: d, found: found}
	}), d.readClient())
}

// Land takes in the outcome of the dialog's calls: what the check of yt-dlp found, the browsers
// found on this computer, the code Google gave, the countdown's ticks, and the source added,
// signed in to or edited. An outcome the
// dialog no longer waits for is dropped, and so is a wait it stopped itself.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the dialog closed, because the source was added or signed in to.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	if d.landLookup(msg) {
		return nil, false, true
	}

	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case startedMsg:
		return d.started(&msg), false, true
	case tickMsg:
		return d.tick(), false, true
	case AddedMsg:
		if msg.Err == nil {
			return nil, true, true
		}

		return d.fail(msg.Err), false, true
	default:
		// No other outcome names the dialog.
		return nil, false, false
	}
}

// busy marks a call in flight, which the status line names.
//
// Parameters:
//   - text: the status line, such as Adding….
//
// Returns:
//   - uint64: the call's number.
func (d *Dialog) busy(text string) uint64 {
	d.phase, d.gen = phaseAdding, d.gen+1
	d.status = form.Status{Text: text, Tone: form.ToneBusy}

	return d.gen
}

// client returns the OAuth client the fields hold, or puts in the status line the first one left
// empty.
//
// Returns:
//   - id: the client ID.
//   - secret: the client secret.
//   - ok: whether both fields hold something.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) client() (id, secret secrets.Secret, ok bool) {
	switch {
	case d.clientID.Empty():
		d.status = form.Status{Text: status.MissingCopy + signindialog.ClientIDWhat, Tone: form.ToneFailed}
	case d.clientSecret.Empty():
		d.status = form.Status{Text: status.MissingCopy + signindialog.ClientSecretWhat, Tone: form.ToneFailed}
	default:
		return secrets.New(d.clientID.Text()), secrets.New(d.clientSecret.Text()), true
	}

	return secrets.Secret{}, secrets.Secret{}, false
}

// fail shows why the call or the sign-in stopped, unless the dialog stopped it itself. A secrets
// store that does not answer, or a secrets file that is locked, hands over to the flow that
// opens it, which opens the dialog again after, with its Google account row checked when it was
// signing in to Google, and a new source's form as it was but for the client secret. Otherwise
// the status line
// says why: on the form, whose fields stay, for a new source, and in place of the code for a
// source signed in to again.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - tea.Cmd: the command that opens the secrets store, or nil.
func (d *Dialog) fail(err error) tea.Cmd {
	if errors.Is(err, context.Canceled) {
		return nil
	}

	d.stopWait()
	d.dropFlow()

	if storeClosed(err) {
		again := d.reopen(err)

		d.phase, d.status = phaseChoosing, form.Status{Text: "", Tone: form.ToneNone}

		return func() tea.Msg { return again }
	}

	d.status = failure(err)

	if d.relink != "" {
		d.phase = phaseFailed

		return nil
	}

	d.phase, d.focus = phaseChoosing, addControl

	return nil
}

// landLookup takes in what the dialog looked up as it opened: what the check of yt-dlp found,
// and the browsers found on this computer.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the message was such a lookup of the dialog's.
func (d *Dialog) landLookup(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case probedMsg:
		if msg.owner == d {
			d.probe = probeStatus(&msg.tools)
		}

		return msg.owner == d
	case browsersMsg:
		if msg.owner == d {
			d.landBrowsers(&msg)
		}

		return msg.owner == d
	case clientMsg:
		if msg.owner == d {
			d.landClient(&msg)
		}

		return msg.owner == d
	default:
		return false
	}
}

// nextTick waits a second before the countdown moves on.
//
// Returns:
//   - tea.Cmd: the tick.
func (d *Dialog) nextTick() tea.Cmd {
	gen := d.gen

	return tea.Tick(tickEvery, func(time.Time) tea.Msg { return tickMsg{owner: d, gen: gen} })
}

// reopen returns the ask for the secrets store that opens the dialog again once the store
// opens: the sign-in of the source signed in to again, the Edit dialog of the source edited,
// with its Google account row checked while the edit signs in to Google, and Add YouTube with
// the Google account row checked and what its form holds but the client secret for a new
// source.
//
// Parameters:
//   - err: why the store did not open.
//
// Returns:
//   - SecretsMsg: the ask.
func (d *Dialog) reopen(err error) SecretsMsg {
	switch {
	case d.relink != "":
		return SecretsMsg{Err: err, Form: nil, Key: d.relink, Reopen: ReopenSignIn}
	case d.editing != "" && d.signsIn():
		return SecretsMsg{Err: err, Form: nil, Key: d.editing, Reopen: ReopenEditGoogle}
	case d.editing != "":
		return SecretsMsg{Err: err, Form: nil, Key: d.editing, Reopen: ReopenEdit}
	default:
		return SecretsMsg{Err: err, Form: d.form(), Key: "", Reopen: ReopenAdd}
	}
}

// started takes in the code Google gave: it shows, its countdown starts, and the wait for its
// approval, then the add, the edit or the sign-in, runs under a context of its own that the
// dialog cancels when it closes. An add or an edit keeps the cookies checked beside the Google
// account.
//
// Parameters:
//   - msg: the outcome of the start.
//
// Returns:
//   - tea.Cmd: the wait and the countdown's first tick, or what fail returns.
func (d *Dialog) started(msg *startedMsg) tea.Cmd {
	if msg.err != nil {
		return d.fail(msg.err)
	}

	ctx, cancel := context.WithCancel(d.deps.Parent)

	d.flow, d.code, d.page = msg.flow, msg.code, msg.page
	d.cancel, d.phase, d.focus = cancel, phaseWaiting, copyControl
	d.expires = d.deps.Now().Add(msg.left)
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	accts, flow, gen := d.deps.Accounts, msg.flow, d.gen
	key, editing := d.relink, d.editing
	name := strings.TrimSpace(d.name.Text())

	return tea.Batch(func() tea.Msg {
		if editing != "" {
			src, err := accts.EditSignIn(ctx, editing, name, flow)

			return AddedMsg{Err: err, Owner: d, Source: src, Gen: gen, Relinked: true}
		}

		if key != "" {
			src, err := accts.SignInAgain(ctx, key, flow)

			return AddedMsg{Err: err, Owner: d, Source: src, Gen: gen, Relinked: true}
		}

		src, _, err := accts.Add(ctx, accounts.KindYouTube, flow)

		return AddedMsg{Err: err, Owner: d, Source: src, Gen: gen, Relinked: false}
	}, d.nextTick())
}

// dropFlow closes the Google sign-in, which drops its refresh token, and forgets its code.
func (d *Dialog) dropFlow() {
	if d.flow != nil {
		_ = d.flow.Close()
	}

	d.flow, d.code, d.page = nil, "", ""
}

// stopWait stops the wait for approval.
func (d *Dialog) stopWait() {
	if d.cancel != nil {
		d.cancel()

		d.cancel = nil
	}
}

// tick moves the countdown on while the code waits for approval, and stops the wait once the
// code expired.
//
// Returns:
//   - tea.Cmd: the next tick, or nil once the code expired or the wait ended.
func (d *Dialog) tick() tea.Cmd {
	if d.phase != phaseWaiting {
		return nil
	}

	if !d.deps.Now().Before(d.expires) {
		return d.fail(google.ErrCodeExpired)
	}

	return d.nextTick()
}

// storeClosed reports whether a failure is the secrets store's, which the flow that opens the
// store fixes: a keyring that does not answer, or a secrets file that is locked or not there yet.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether the store is closed.
func storeClosed(err error) bool {
	return errors.Is(err, secrets.ErrUnavailable) || errors.Is(err, secrets.ErrLocked) ||
		errors.Is(err, secrets.ErrNoFile)
}

// startOutcome takes a started Google sign-in's first step and returns the outcome of the start,
// with how long its code stays valid by the system clock, which the dialog's own clock counts
// down from.
//
// Parameters:
//   - ctx: bounds the first step.
//   - owner: the dialog that asked.
//   - gen: the call's number.
//   - flow: the sign-in, or nil.
//   - err: the start's failure, or nil.
//
// Returns:
//   - startedMsg: the outcome.
func startOutcome(ctx context.Context, owner any, gen uint64, flow signin.Flow, err error) startedMsg {
	var prompt signin.Prompt

	if err == nil {
		var step signin.Step

		step, err = flow.Next(ctx)

		first, ok := step.(signin.Prompt)
		if err == nil && !ok {
			err = signin.ErrNeedsUser
		}

		prompt = first
	}

	if err != nil {
		if flow != nil {
			_ = flow.Close()
		}

		return startedMsg{err: err, flow: nil, code: "", page: "", owner: owner, left: 0, gen: gen}
	}

	return startedMsg{
		err: nil, flow: flow, code: prompt.Code, page: prompt.URL, owner: owner, left: prompt.Expires, gen: gen,
	}
}
