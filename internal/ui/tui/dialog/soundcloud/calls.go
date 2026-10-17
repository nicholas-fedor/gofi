// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"errors"
	"net/url"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/oauth"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Copy of the SoundCloud dialog. The boards show the title, the form's lines and the wait's;
// the status lines of a failure show on no board.
const (
	// title is the Add SoundCloud dialog's title.
	title = "Add SoundCloud"
	// appCopy says where the user's app comes from.
	appCopy = "Your own app from soundcloud.com/you/apps."
	// redirectLabelCopy comes before the redirect address to register with the app.
	redirectLabelCopy = "Redirect URI "
	// authorizeCopy is the page where the user allows gofi, as the wait shows it.
	authorizeCopy = "secure.soundcloud.com/authorize"
	// allowCopy follows the page where the user allows gofi.
	allowCopy = " and allow gofi."
	// pasteLabelCopy labels the field the browser's address is pasted in.
	pasteLabelCopy = "Or paste the address your browser opened"
	// noListenLeadCopy starts the wait's status line when the redirect address cannot be bound.
	noListenLeadCopy = "Cannot listen on "
	// noListenTailCopy ends the wait's status line when the redirect address cannot be bound.
	noListenTailCopy = " · paste the address"
	// pasteMissingCopy is the status line of an empty paste.
	pasteMissingCopy = "Paste the address your browser opened"
	// notRedirectCopy is the status line of a pasted address that is not the redirect address.
	notRedirectCopy = "That is not the redirect address"
	// otherSignInCopy is the status line of a pasted address of another sign-in, or with no code.
	otherSignInCopy = "That address is not from this sign-in"
	// deniedCopy is the status line of a sign-in the user refused on SoundCloud.
	deniedCopy = "The SoundCloud account denied access"
	// wrongAppCopy is the status line of an app SoundCloud refuses.
	wrongAppCopy = "Wrong client ID or client secret"
	// codeRefusedCopy is the status line of a code SoundCloud refuses.
	codeRefusedCopy = "SoundCloud refused the code · check the redirect URI"
	// limitedCopy is the status line of an app SoundCloud is limiting.
	limitedCopy = "SoundCloud is limiting this app for now"
)

// Open starts what the dialog starts as it opens: for a source signed in to again, the sign-in
// with the app the source keeps, and for a new source nothing, since the form asks for the app
// first.
//
// Returns:
//   - tea.Cmd: the start, which delivers a startedMsg, or nil for a new source.
func (d *Dialog[S]) Open() tea.Cmd {
	if d.source == nil {
		return nil
	}

	d.starting, d.gen = true, d.gen+1
	d.status = d.restingStatus()

	ctx, adder, key, gen := d.ctx, d.deps.Adder, d.source.Key, d.gen

	return d.deps.Run(func(context.Context) tea.Msg {
		link, err := adder.StartSoundCloudAgain(ctx, key)

		return startedOrClosed(ctx, link, err, d, gen)
	})
}

// added takes in the outcome of the add or of the sign-in again: an approved sign-in closes the
// dialog, and the model takes in the source. A failed sign-in of a new source goes back to the
// form with its fields kept and the focus on Add source, to say why, and a failed sign-in again
// says why in place of the wait. A wait the dialog stopped itself says nothing.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - bool: whether the dialog closed.
func (d *Dialog[S]) added(msg *AddedMsg[S]) bool {
	d.waiting = false

	switch {
	case msg.Err == nil:
		return true
	case errors.Is(msg.Err, context.Canceled):
		return false
	default:
		d.fail(failure(msg.Err))

		return false
	}
}

// fail stops the sign-in and says why: a new source's goes back to the form, and a sign-in again
// keeps its step.
//
// Parameters:
//   - line: why the sign-in stopped.
func (d *Dialog[S]) fail(line form.Status) {
	if d.source != nil {
		d.status = line

		return
	}

	d.stopWait()

	if d.link != nil {
		_ = d.link.Close()

		d.link = nil
	}

	d.gen, d.pastes = d.gen+1, d.pastes+1
	d.phase, d.waiting, d.pasting, d.status = phaseForm, false, false, line
	d.focus = form.Focus{At: addControl, Count: formControls}
	d.address.Wipe()
}

// pasteAddress checks the pasted address and trades its code, unless a paste is in flight, the
// sign-in has not started, or the field is empty.
//
// Returns:
//   - tea.Cmd: the paste, which delivers a pastedMsg, or nil.
func (d *Dialog[S]) pasteAddress() tea.Cmd {
	switch {
	case d.pasting, d.link == nil:
		return nil
	case d.address.Empty():
		d.status = form.Status{Text: pasteMissingCopy, Tone: form.ToneFailed}

		return nil
	default:
	}

	d.pasting, d.pastes = true, d.pastes+1
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	ctx, link, address, gen := d.ctx, d.link, d.address.Text(), d.pastes

	return d.deps.Run(func(context.Context) tea.Msg {
		return pastedMsg{err: link.Paste(ctx, address), owner: d, gen: gen}
	})
}

// pasted takes in the outcome of a paste. An approved sign-in reads Adding… while the add runs,
// which starts again when the wait had stopped. An address that is not this sign-in's says so
// and keeps the wait, and a trade that fails stops the sign-in as a failed wait does.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the add, or nil.
func (d *Dialog[S]) pasted(msg *pastedMsg) tea.Cmd {
	d.pasting = false

	switch {
	case msg.err == nil:
		d.status = form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}
		if d.waiting {
			return nil
		}

		return d.waitAndAdd()
	case errors.Is(msg.err, context.Canceled):
		return nil
	case errors.Is(msg.err, oauth.ErrNotRedirect), errors.Is(msg.err, oauth.ErrState),
		errors.Is(msg.err, oauth.ErrNoCode):
		d.status = failure(msg.err)

		return nil
	default:
		d.fail(failure(msg.err))

		return nil
	}
}

// restingStatus returns the status line while no call says otherwise: none in the form, and in
// the wait, Connecting… while the sign-in starts, then Waiting for approval, or why gofi cannot
// listen for the browser, which leaves the sign-in to a pasted address.
//
// Returns:
//   - form.Status: the status line.
func (d *Dialog[S]) restingStatus() form.Status {
	switch {
	case d.phase != phaseAuthorize:
		return form.Status{Text: "", Tone: form.ToneNone}
	case d.link == nil:
		return form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}
	case d.link.Listening() != nil:
		return form.Status{
			Text: noListenLeadCopy + redirectHost(d.link.Redirect()) + noListenTailCopy, Tone: form.ToneWarn,
		}
	default:
		return form.Status{Text: signin.WaitingCopy, Tone: form.ToneBusy}
	}
}

// start starts the sign-in with the app the form names, unless a start is in flight or a field
// is empty. The fields keep what was typed.
//
// Returns:
//   - tea.Cmd: the start, which delivers a startedMsg, or nil.
func (d *Dialog[S]) start() tea.Cmd {
	switch {
	case d.starting:
		return nil
	case strings.TrimSpace(d.id.Text()) == "":
		d.status = form.Status{Text: status.MissingCopy + signin.ClientIDWhat, Tone: form.ToneFailed}

		return nil
	case strings.TrimSpace(d.secret.Text()) == "":
		d.status = form.Status{Text: status.MissingCopy + signin.ClientSecretWhat, Tone: form.ToneFailed}

		return nil
	default:
	}

	d.starting, d.gen = true, d.gen+1

	ctx, adder, id, secret, gen := d.ctx, d.deps.Adder, d.id.Secret(), d.secret.Secret(), d.gen

	return d.deps.Run(func(context.Context) tea.Msg {
		link, err := adder.StartSoundCloud(ctx, id, secret)

		return startedOrClosed(ctx, link, err, d, gen)
	})
}

// started takes in the started sign-in: the wait shows with the focus in the address field, and
// the wait for approval runs. A start that failed says why.
//
// Parameters:
//   - msg: the outcome of the start.
//
// Returns:
//   - tea.Cmd: the wait, or nil when the start failed.
func (d *Dialog[S]) started(msg *startedMsg) tea.Cmd {
	d.starting = false

	if msg.err != nil {
		d.status = failure(msg.err)

		return nil
	}

	d.link, d.phase = msg.link, phaseAuthorize
	d.focus = form.Focus{At: addressControl, Count: waitControls}
	d.status = d.restingStatus()

	return d.waitAndAdd()
}

// stopWait stops the wait for approval.
func (d *Dialog[S]) stopWait() {
	if d.cancel != nil {
		d.cancel()

		d.cancel = nil
	}
}

// waitAndAdd waits for the sign-in's approval, by the browser or a paste, then adds the source,
// or keeps the sign-in for the source signed in to again, under a context of its own that the
// dialog cancels when it closes.
//
// Returns:
//   - tea.Cmd: the call, which delivers a AddedMsg.
func (d *Dialog[S]) waitAndAdd() tea.Cmd {
	ctx, cancel := context.WithCancel(d.ctx) //nolint:gosec // stopWait calls cancel, as Release does.

	d.cancel, d.waiting = cancel, true

	adder, link, source, gen := d.deps.Adder, d.link, d.source, d.gen

	return func() tea.Msg {
		if source != nil {
			src, err := adder.RelinkSoundCloud(ctx, source.Key, link)

			return AddedMsg[S]{Err: err, Owner: d, Source: src, Gen: gen, Relinked: true}
		}

		src, err := adder.AddSoundCloud(ctx, link)

		return AddedMsg[S]{Err: err, Owner: d, Source: src, Gen: gen, Relinked: false}
	}
}

// redirectHost returns the host and port of a redirect address, as the wait names it.
//
// Parameters:
//   - redirect: the redirect address.
//
// Returns:
//   - string: such as 127.0.0.1:8765, or the address as it is when it does not parse.
func redirectHost(redirect string) string {
	parsed, err := url.Parse(redirect)
	if err != nil || parsed.Host == "" {
		return redirect
	}

	return parsed.Host
}

// failure returns the status line of a failed sign-in, in the dialog's own words for
// the failures it tells apart, or as [status.Failed] words it.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line.
func failure(err error) form.Status {
	var text string

	switch {
	case errors.Is(err, oauth.ErrNotRedirect):
		text = notRedirectCopy
	case errors.Is(err, oauth.ErrState), errors.Is(err, oauth.ErrNoCode):
		text = otherSignInCopy
	case errors.Is(err, oauth.ErrDenied):
		text = deniedCopy
	case errors.Is(err, oauth.ErrInvalidClient):
		text = wrongAppCopy
	case errors.Is(err, oauth.ErrCodeRefused):
		text = codeRefusedCopy
	case errors.Is(err, soundcloud.ErrRateLimited):
		text = limitedCopy
	default:
		return status.Failed(err)
	}

	return form.Status{Text: text, Tone: form.ToneFailed}
}

// startedOrClosed returns the outcome of a start, and stops listening for a sign-in that started
// after its dialog closed, so no listener outlives the dialog.
//
// Parameters:
//   - ctx: the dialog's context, which ends as the dialog closes.
//   - link: the sign-in, or nil.
//   - err: the start's failure, or nil.
//   - owner: the dialog.
//   - gen: the call's number.
//
// Returns:
//   - startedMsg: the outcome.
func startedOrClosed(
	ctx context.Context, link *soundcloud.Link, err error, owner any, gen uint64,
) startedMsg {
	if err == nil && ctx.Err() != nil {
		_ = link.Close()

		link, err = nil, context.Cause(ctx)
	}

	return startedMsg{err: err, link: link, owner: owner, gen: gen}
}
