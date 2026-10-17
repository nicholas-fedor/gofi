// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"net/url"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/oauth"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Copy of the SoundCloud dialog. The boards show the title, the form's lines and the wait's;
// the status lines of a failure show on no board.
const (
	// soundcloudTitle is the Add SoundCloud dialog's title.
	soundcloudTitle = "Add SoundCloud"
	// soundcloudAppCopy says where the user's app comes from.
	soundcloudAppCopy = "Your own app from soundcloud.com/you/apps."
	// redirectLabelCopy comes before the redirect address to register with the app.
	redirectLabelCopy = "Redirect URI "
	// soundcloudAuthorizeCopy is the page where the user allows gofi, as the wait shows it.
	soundcloudAuthorizeCopy = "secure.soundcloud.com/authorize"
	// soundcloudAllowCopy follows the page where the user allows gofi.
	soundcloudAllowCopy = " and allow gofi."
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
	// soundcloudDeniedCopy is the status line of a sign-in the user refused on SoundCloud.
	soundcloudDeniedCopy = "The SoundCloud account denied access"
	// wrongAppCopy is the status line of an app SoundCloud refuses.
	wrongAppCopy = "Wrong client ID or client secret"
	// codeRefusedCopy is the status line of a code SoundCloud refuses.
	codeRefusedCopy = "SoundCloud refused the code · check the redirect URI"
	// soundcloudLimitedCopy is the status line of an app SoundCloud is limiting.
	soundcloudLimitedCopy = "SoundCloud is limiting this app for now"
)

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
func (d *soundcloudDialog) added(msg *soundcloudAddedMsg) bool {
	d.waiting = false

	switch {
	case msg.err == nil:
		return true
	case errors.Is(msg.err, context.Canceled):
		return false
	default:
		d.fail(soundcloudFailure(msg.err))

		return false
	}
}

// fail stops the sign-in and says why: a new source's goes back to the form, and a sign-in again
// keeps its step.
//
// Parameters:
//   - status: why the sign-in stopped.
func (d *soundcloudDialog) fail(status form.Status) {
	if d.source != nil {
		d.status = status

		return
	}

	d.stopWait()

	if d.link != nil {
		_ = d.link.Close()

		d.link = nil
	}

	d.gen, d.pastes = d.gen+1, d.pastes+1
	d.phase, d.waiting, d.pasting, d.status = soundcloudForm, false, false, status
	d.focus = form.Focus{At: soundcloudAddControl, Count: soundcloudFormControls}
	d.address.Wipe()
}

// pasteAddress checks the pasted address and trades its code, unless a paste is in flight, the
// sign-in has not started, or the field is empty.
//
// Returns:
//   - tea.Cmd: the paste, which delivers a soundcloudPastedMsg, or nil.
func (d *soundcloudDialog) pasteAddress() tea.Cmd {
	switch {
	case d.pasting, d.link == nil:
		return nil
	case d.address.Empty():
		d.status = form.Status{Text: pasteMissingCopy, Tone: form.ToneFailed}

		return nil
	default:
	}

	d.pasting, d.pastes = true, d.pastes+1
	d.status = form.Status{Text: connectingCopy, Tone: form.ToneBusy}

	ctx, link, address, gen := d.ctx, d.link, d.address.Text(), d.pastes

	return d.run(func(context.Context) tea.Msg {
		return soundcloudPastedMsg{err: link.Paste(ctx, address), owner: d, gen: gen}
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
func (d *soundcloudDialog) pasted(msg *soundcloudPastedMsg) tea.Cmd {
	d.pasting = false

	switch {
	case msg.err == nil:
		d.status = form.Status{Text: addingCopy, Tone: form.ToneBusy}
		if d.waiting {
			return nil
		}

		return d.waitAndAdd()
	case errors.Is(msg.err, context.Canceled):
		return nil
	case errors.Is(msg.err, oauth.ErrNotRedirect), errors.Is(msg.err, oauth.ErrState),
		errors.Is(msg.err, oauth.ErrNoCode):
		d.status = soundcloudFailure(msg.err)

		return nil
	default:
		d.fail(soundcloudFailure(msg.err))

		return nil
	}
}

// restingStatus returns the status line while no call says otherwise: none in the form, and in
// the wait, Connecting… while the sign-in starts, then Waiting for approval, or why gofi cannot
// listen for the browser, which leaves the sign-in to a pasted address.
//
// Returns:
//   - form.Status: the status line.
func (d *soundcloudDialog) restingStatus() form.Status {
	switch {
	case d.phase != soundcloudAuthorize:
		return form.Status{Text: "", Tone: form.ToneNone}
	case d.link == nil:
		return form.Status{Text: connectingCopy, Tone: form.ToneBusy}
	case d.link.Listening() != nil:
		return form.Status{
			Text: noListenLeadCopy + redirectHost(d.link.Redirect()) + noListenTailCopy, Tone: form.ToneWarn,
		}
	default:
		return form.Status{Text: plexWaitingCopy, Tone: form.ToneBusy}
	}
}

// start starts the sign-in with the app the form names, unless a start is in flight or a field
// is empty. The fields keep what was typed.
//
// Returns:
//   - tea.Cmd: the start, which delivers a soundcloudStartedMsg, or nil.
func (d *soundcloudDialog) start() tea.Cmd {
	switch {
	case d.starting:
		return nil
	case strings.TrimSpace(d.id.Text()) == "":
		d.status = form.Status{Text: missingCopy + clientIDWhat, Tone: form.ToneFailed}

		return nil
	case strings.TrimSpace(d.secret.Text()) == "":
		d.status = form.Status{Text: missingCopy + clientSecretWhat, Tone: form.ToneFailed}

		return nil
	default:
	}

	d.starting, d.gen = true, d.gen+1

	ctx, adder, id, secret, gen := d.ctx, d.adder, d.id.Secret(), d.secret.Secret(), d.gen

	return d.run(func(context.Context) tea.Msg {
		link, err := adder.StartSoundCloud(ctx, id, secret)

		return startedOrClosed(ctx, link, err, d, gen)
	})
}

// startAgain starts the sign-in again with the app the source keeps, as the dialog opens.
//
// Returns:
//   - tea.Cmd: the start, which delivers a soundcloudStartedMsg.
func (d *soundcloudDialog) startAgain() tea.Cmd {
	d.starting, d.gen = true, d.gen+1
	d.status = d.restingStatus()

	ctx, adder, key, gen := d.ctx, d.adder, d.source.Key, d.gen

	return d.run(func(context.Context) tea.Msg {
		link, err := adder.StartSoundCloudAgain(ctx, key)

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
func (d *soundcloudDialog) started(msg *soundcloudStartedMsg) tea.Cmd {
	d.starting = false

	if msg.err != nil {
		d.status = soundcloudFailure(msg.err)

		return nil
	}

	d.link, d.phase = msg.link, soundcloudAuthorize
	d.focus = form.Focus{At: soundcloudAddressControl, Count: soundcloudWaitControls}
	d.status = d.restingStatus()

	return d.waitAndAdd()
}

// stopWait stops the wait for approval.
func (d *soundcloudDialog) stopWait() {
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
//   - tea.Cmd: the call, which delivers a soundcloudAddedMsg.
func (d *soundcloudDialog) waitAndAdd() tea.Cmd {
	ctx, cancel := context.WithCancel(d.ctx)

	d.cancel, d.waiting = cancel, true

	adder, link, source, gen := d.adder, d.link, d.source, d.gen

	return func() tea.Msg {
		if source != nil {
			src, err := adder.RelinkSoundCloud(ctx, source.Key, link)

			return soundcloudAddedMsg{err: err, owner: d, src: src, gen: gen, relinked: true}
		}

		src, err := adder.AddSoundCloud(ctx, link)

		return soundcloudAddedMsg{err: err, owner: d, src: src, gen: gen, relinked: false}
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

// soundcloudFailure returns the status line of a failed sign-in, in the dialog's own words for
// the failures it tells apart, or as failedStatus words it.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line.
func soundcloudFailure(err error) form.Status {
	var text string

	switch {
	case errors.Is(err, oauth.ErrNotRedirect):
		text = notRedirectCopy
	case errors.Is(err, oauth.ErrState), errors.Is(err, oauth.ErrNoCode):
		text = otherSignInCopy
	case errors.Is(err, oauth.ErrDenied):
		text = soundcloudDeniedCopy
	case errors.Is(err, oauth.ErrInvalidClient):
		text = wrongAppCopy
	case errors.Is(err, oauth.ErrCodeRefused):
		text = codeRefusedCopy
	case errors.Is(err, soundcloud.ErrRateLimited):
		text = soundcloudLimitedCopy
	default:
		return failedStatus(err)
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
//   - soundcloudStartedMsg: the outcome.
func startedOrClosed(
	ctx context.Context, link *soundcloud.Link, err error, owner *soundcloudDialog, gen uint64,
) soundcloudStartedMsg {
	if err == nil && ctx.Err() != nil {
		_ = link.Close()

		link, err = nil, context.Cause(ctx)
	}

	return soundcloudStartedMsg{err: err, link: link, owner: owner, gen: gen}
}
