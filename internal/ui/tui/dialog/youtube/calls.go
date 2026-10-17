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
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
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
func (d *Dialog[S]) Open() tea.Cmd {
	adder, gen, key := d.deps.Adder, d.gen, d.relink

	if key != "" {
		return d.deps.Run(func(ctx context.Context) tea.Msg {
			link, err := adder.StartYouTubeAgain(ctx, key)

			return startOutcome(d, gen, link, err)
		})
	}

	return tea.Batch(d.deps.Run(func(ctx context.Context) tea.Msg {
		return probedMsg{owner: d, tools: adder.ProbeYouTube(ctx)}
	}), d.deps.Run(func(ctx context.Context) tea.Msg {
		found, err := adder.FoundBrowsers(ctx)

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
func (d *Dialog[S]) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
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
	case AddedMsg[S]:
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
func (d *Dialog[S]) busy(text string) uint64 {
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
func (d *Dialog[S]) client() (id, secret secrets.Secret, ok bool) {
	switch {
	case d.clientID.Empty():
		d.status = form.Status{Text: status.MissingCopy + signin.ClientIDWhat, Tone: form.ToneFailed}
	case d.clientSecret.Empty():
		d.status = form.Status{Text: status.MissingCopy + signin.ClientSecretWhat, Tone: form.ToneFailed}
	default:
		return d.clientID.Secret(), d.clientSecret.Secret(), true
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
func (d *Dialog[S]) fail(err error) tea.Cmd {
	if errors.Is(err, context.Canceled) {
		return nil
	}

	d.stopWait()

	d.link = nil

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
func (d *Dialog[S]) landLookup(msg tea.Msg) bool {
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
func (d *Dialog[S]) nextTick() tea.Cmd {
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
func (d *Dialog[S]) reopen(err error) SecretsMsg {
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
func (d *Dialog[S]) started(msg *startedMsg) tea.Cmd {
	if msg.err != nil {
		return d.fail(msg.err)
	}

	ctx, cancel := context.WithCancel(d.deps.Parent) //nolint:gosec // stopWait calls cancel, as Release does.

	d.link, d.cancel, d.phase, d.focus = msg.link, cancel, phaseWaiting, copyControl
	d.expires = d.deps.Now().Add(msg.left)
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	adder, editor, link, gen := d.deps.Adder, d.deps.Editor, msg.link, d.gen
	key, editing, cookies := d.relink, d.editing, d.keep
	name := strings.TrimSpace(d.name.Text())

	return tea.Batch(func() tea.Msg {
		if editing != "" {
			src, err := editor.EditYouTubeGoogle(ctx, editing, name, link, cookies)

			return AddedMsg[S]{Err: err, Owner: d, Source: src, Gen: gen, Relinked: true}
		}

		if key != "" {
			src, err := adder.RelinkYouTube(ctx, key, link)

			return AddedMsg[S]{Err: err, Owner: d, Source: src, Gen: gen, Relinked: true}
		}

		src, err := adder.AddYouTubeGoogle(ctx, link, cookies)

		return AddedMsg[S]{Err: err, Owner: d, Source: src, Gen: gen, Relinked: false}
	}, d.nextTick())
}

// stopWait stops the wait for approval.
func (d *Dialog[S]) stopWait() {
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
func (d *Dialog[S]) tick() tea.Cmd {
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

// startOutcome returns the outcome of starting a Google sign-in, with how long its code stays
// valid by the system clock, which the dialog's own clock counts down from.
//
// Parameters:
//   - owner: the dialog that asked.
//   - gen: the call's number.
//   - link: the sign-in, or nil.
//   - err: the failure, or nil.
//
// Returns:
//   - startedMsg: the outcome.
func startOutcome(owner any, gen uint64, link *youtube.GoogleLink, err error) startedMsg {
	var left time.Duration

	if err == nil {
		left = time.Until(link.Expires())
	}

	return startedMsg{err: err, link: link, owner: owner, left: left, gen: gen}
}
