// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// youtubeProbedMsg delivers what the check of yt-dlp found.
type youtubeProbedMsg struct {
	// owner is the dialog that asked.
	owner *youtubeDialog
	// tools is what was found.
	tools ytdlp.Toolchain
}

// youtubeStartedMsg delivers the outcome of starting a Google sign-in.
type youtubeStartedMsg struct {
	// err is the failure, or nil.
	err error
	// link is the sign-in.
	link *youtube.GoogleLink
	// owner is the dialog that asked.
	owner *youtubeDialog
	// left is how long the code stays valid.
	left time.Duration
	// gen is the call's number.
	gen uint64
}

// youtubeTickMsg moves the countdown of the code on by a second.
type youtubeTickMsg struct {
	// owner is the dialog whose countdown it is.
	owner *youtubeDialog
	// gen is the wait's number.
	gen uint64
}

// youtubeAddedMsg delivers the outcome of adding a YouTube source, or of signing in to its
// Google account again. A source added or signed in to changes the sources whether its dialog
// still shows or not.
type youtubeAddedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner *youtubeDialog
	// src is the source the TUI lists.
	src Source
	// gen is the call's number.
	gen uint64
	// relinked reports whether the user signed in to a source already added.
	relinked bool
}

// Timing and links of the Add YouTube dialog's calls.
const (
	// youtubeTick is how often the countdown of the code moves on.
	youtubeTick = time.Second
	// httpsScheme starts Google's device page, which the dialog shows without it.
	httpsScheme = "https://"
)

// busy marks a call in flight, which the status line names.
//
// Parameters:
//   - text: the status line, such as Adding….
//
// Returns:
//   - uint64: the call's number.
func (d *youtubeDialog) busy(text string) uint64 {
	d.phase, d.gen = youtubeAdding, d.gen+1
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
func (d *youtubeDialog) client() (id, secret secrets.Secret, ok bool) {
	switch {
	case d.clientID.Empty():
		d.status = form.Status{Text: missingCopy + clientIDWhat, Tone: form.ToneFailed}
	case d.clientSecret.Empty():
		d.status = form.Status{Text: missingCopy + clientSecretWhat, Tone: form.ToneFailed}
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
func (d *youtubeDialog) fail(err error) tea.Cmd {
	if errors.Is(err, context.Canceled) {
		return nil
	}

	d.stopWait()

	d.link = nil

	if errors.Is(err, secrets.ErrUnavailable) || errors.Is(err, errSecretsLocked) || errors.Is(err, secrets.ErrNoFile) {
		flow := d.reopen()

		d.phase, d.status = youtubeChoosing, form.Status{Text: "", Tone: form.ToneNone}

		return func() tea.Msg { return secretsCheckedMsg{err: err, flow: flow, choice: keyringFileControl} }
	}

	d.status = youtubeFailedStatus(err)

	if d.relink != "" {
		d.phase = youtubeFailed

		return nil
	}

	d.phase, d.focus = youtubeChoosing, youtubeAddControl

	return nil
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
func (d *youtubeDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	if d.landLookup(msg) {
		return nil, false, true
	}

	current, mine := claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case youtubeStartedMsg:
		return d.started(&msg), false, true
	case youtubeTickMsg:
		return d.tick(), false, true
	case youtubeAddedMsg:
		if msg.err == nil {
			return nil, true, true
		}

		return d.fail(msg.err), false, true
	default:
		// No other outcome names the dialog.
		return nil, false, false
	}
}

// landLookup takes in what the dialog looked up as it opened: what the check of yt-dlp found,
// and the browsers found on this computer.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the message was such a lookup of the dialog's.
func (d *youtubeDialog) landLookup(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case youtubeProbedMsg:
		if msg.owner == d {
			d.probe = probeStatus(&msg.tools)
		}

		return msg.owner == d
	case youtubeBrowsersMsg:
		if msg.owner == d {
			d.landBrowsers(&msg)
		}

		return msg.owner == d
	case youtubeClientMsg:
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
func (d *youtubeDialog) nextTick() tea.Cmd {
	gen := d.gen

	return tea.Tick(youtubeTick, func(time.Time) tea.Msg { return youtubeTickMsg{owner: d, gen: gen} })
}

// open returns what the dialog starts as it opens: the check of yt-dlp and the search for the
// browsers on this computer for a new source or an edit, with the read of the client ID an
// edited source keeps, and the new sign-in for a source signed in to again.
//
// Returns:
//   - tea.Cmd: the check, the search and the read, which deliver a youtubeProbedMsg, a
//     youtubeBrowsersMsg and a youtubeClientMsg, or the start, which delivers a
//     youtubeStartedMsg.
func (d *youtubeDialog) open() tea.Cmd {
	adder, gen, key := d.adder, d.gen, d.relink

	if key != "" {
		return d.run(func(ctx context.Context) tea.Msg {
			link, err := adder.StartYouTubeAgain(ctx, key)

			return startedMsg(d, gen, link, err)
		})
	}

	return tea.Batch(d.run(func(ctx context.Context) tea.Msg {
		return youtubeProbedMsg{owner: d, tools: adder.ProbeYouTube(ctx)}
	}), d.run(func(ctx context.Context) tea.Msg {
		found, err := adder.FoundBrowsers(ctx)

		return youtubeBrowsersMsg{err: err, owner: d, found: found}
	}), d.readClient())
}

// reopen returns the flow that opens the dialog again once the secrets store opens: the sign-in
// of the source signed in to again, the Edit dialog of the source edited, with its Google account
// row checked while the edit signs in to Google, and Add YouTube with the Google account row
// checked and what its form holds but the client secret for a new source.
//
// Returns:
//   - serverFlow: the flow.
func (d *youtubeDialog) reopen() serverFlow {
	switch {
	case d.relink != "":
		return serverFlow{form: nil, key: d.relink, kind: flowSignIn}
	case d.editing != "" && d.signsIn():
		return serverFlow{form: nil, key: d.editing, kind: flowEditYouTubeGoogle}
	case d.editing != "":
		return serverFlow{form: nil, key: d.editing, kind: flowEdit}
	default:
		return serverFlow{form: d.form(), key: "", kind: flowYouTubeGoogle}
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
func (d *youtubeDialog) started(msg *youtubeStartedMsg) tea.Cmd {
	if msg.err != nil {
		return d.fail(msg.err)
	}

	ctx, cancel := context.WithCancel(d.parent)

	d.link, d.cancel, d.phase, d.focus = msg.link, cancel, youtubeWaiting, youtubeCopyControl
	d.expires = d.now().Add(msg.left)
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	adder, link, gen, key, editing, cookies := d.adder, msg.link, d.gen, d.relink, d.editing, d.keep
	name := strings.TrimSpace(d.name.Text())

	return tea.Batch(func() tea.Msg {
		if editing != "" {
			src, err := adder.EditYouTubeGoogle(ctx, editing, name, link, cookies)

			return youtubeAddedMsg{err: err, owner: d, src: src, gen: gen, relinked: true}
		}

		if key != "" {
			src, err := adder.RelinkYouTube(ctx, key, link)

			return youtubeAddedMsg{err: err, owner: d, src: src, gen: gen, relinked: true}
		}

		src, err := adder.AddYouTubeGoogle(ctx, link, cookies)

		return youtubeAddedMsg{err: err, owner: d, src: src, gen: gen, relinked: false}
	}, d.nextTick())
}

// stopWait stops the wait for approval.
func (d *youtubeDialog) stopWait() {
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
func (d *youtubeDialog) tick() tea.Cmd {
	if d.phase != youtubeWaiting {
		return nil
	}

	if !d.now().Before(d.expires) {
		return d.fail(google.ErrCodeExpired)
	}

	return d.nextTick()
}

// startedMsg returns the outcome of starting a Google sign-in, with how long its code stays
// valid by the system clock, which the dialog's own clock counts down from.
//
// Parameters:
//   - owner: the dialog that asked.
//   - gen: the call's number.
//   - link: the sign-in, or nil.
//   - err: the failure, or nil.
//
// Returns:
//   - youtubeStartedMsg: the outcome.
func startedMsg(owner *youtubeDialog, gen uint64, link *youtube.GoogleLink, err error) youtubeStartedMsg {
	var left time.Duration

	if err == nil {
		left = time.Until(link.Expires())
	}

	return youtubeStartedMsg{err: err, link: link, owner: owner, left: left, gen: gen}
}
