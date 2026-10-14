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
)

// youtubeProbedMsg delivers what the check of yt-dlp found.
type youtubeProbedMsg struct {
	// owner is the dialog that asked.
	owner *youtubeDialog
	// tools is what was found.
	tools youtube.Toolchain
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

// add starts adding the source the chosen way, unless a call is in flight: at once with no
// account, or with a browser's cookies once yt-dlp can read the profile, and with a Google
// account once Google gives a code for the client. A field left empty, or a profile yt-dlp
// cannot read, puts its refusal in the status line. An edit saves instead, as save does.
//
// Returns:
//   - tea.Cmd: the add, which delivers a youtubeAddedMsg, the start, which delivers a
//     youtubeStartedMsg, or nil.
func (d *youtubeDialog) add() tea.Cmd {
	if d.phase != youtubeChoosing {
		return nil
	}

	if d.editing != "" {
		return d.save()
	}

	adder := d.adder

	switch d.mode {
	case youtube.ModeCookies:
		cookies, err := youtube.NewCookies(d.browserName(), d.profileName())
		if err != nil {
			d.status = youtubeFailedStatus(err)

			return nil
		}

		gen := d.busy(addingCopy)

		return d.run(func(ctx context.Context) tea.Msg {
			src, addErr := adder.AddYouTubeCookies(ctx, cookies)

			return youtubeAddedMsg{err: addErr, owner: d, src: src, gen: gen, relinked: false}
		})
	case youtube.ModeGoogle:
		return d.startGoogle()
	default:
		gen := d.busy(addingCopy)

		return d.run(func(ctx context.Context) tea.Msg {
			src, err := adder.AddYouTube(ctx)

			return youtubeAddedMsg{err: err, owner: d, src: src, gen: gen, relinked: false}
		})
	}
}

// busy marks a call in flight, which the status line names.
//
// Parameters:
//   - text: the status line, such as Adding….
//
// Returns:
//   - uint64: the call's number.
func (d *youtubeDialog) busy(text string) uint64 {
	d.phase, d.gen = youtubeAdding, d.gen+1
	d.status = flowStatus{text: text, tone: toneBusy}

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
	case d.clientID.empty():
		d.status = flowStatus{text: missingCopy + clientIDWhat, tone: toneFailed}
	case d.clientSecret.empty():
		d.status = flowStatus{text: missingCopy + clientSecretWhat, tone: toneFailed}
	default:
		return d.clientID.secret(), d.clientSecret.secret(), true
	}

	return secrets.Secret{}, secrets.Secret{}, false
}

// fail shows why the call or the sign-in stopped, unless the dialog stopped it itself. A secrets
// store that does not answer, or a secrets file that is locked, hands over to the flow that
// opens it, which opens the dialog again on the Google account after. Otherwise the status line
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
		flow := serverFlow{key: d.relink, kind: flowYouTubeGoogle}

		switch {
		case d.relink != "":
			flow.kind = flowSignIn
		case d.editing != "":
			flow = serverFlow{key: d.editing, kind: flowEdit}
		default:
			// A new source opens the Add YouTube dialog on the Google account again.
		}

		d.phase, d.status = youtubeChoosing, flowStatus{text: "", tone: toneNone}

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

// land takes in the outcome of the dialog's calls: what the check of yt-dlp found, the browsers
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
func (d *youtubeDialog) land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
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
// browsers on this computer for a new source or an edit, and the new sign-in for a source signed
// in to again.
//
// Returns:
//   - tea.Cmd: the check and the search, which deliver a youtubeProbedMsg and a
//     youtubeBrowsersMsg, or the start, which delivers a youtubeStartedMsg.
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
	}))
}

// started takes in the code Google gave: it shows, its countdown starts, and the wait for its
// approval, then the add or the sign-in, runs under a context of its own that the dialog
// cancels when it closes.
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
	d.status = flowStatus{text: "", tone: toneNone}

	adder, link, gen, key, editing := d.adder, msg.link, d.gen, d.relink, d.editing
	name := strings.TrimSpace(d.name.text())

	return tea.Batch(func() tea.Msg {
		if editing != "" {
			src, err := adder.EditYouTubeGoogle(ctx, editing, name, link)

			return youtubeAddedMsg{err: err, owner: d, src: src, gen: gen, relinked: true}
		}

		if key != "" {
			src, err := adder.RelinkYouTube(ctx, key, link)

			return youtubeAddedMsg{err: err, owner: d, src: src, gen: gen, relinked: true}
		}

		src, err := adder.AddYouTubeGoogle(ctx, link)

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
