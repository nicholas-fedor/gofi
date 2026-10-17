// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// soundcloudPhase is where the SoundCloud dialog's sign-in stands.
type soundcloudPhase int

// soundcloudDialog is the Add SoundCloud dialog: the user's own app, its client ID and its
// client secret, masked, then the step that waits for the user to allow gofi on SoundCloud,
// which the browser reaching gofi's redirect address or the address it ended on pasted by hand
// approves, whichever comes first. The same step, titled Sign in to and the source's name, signs
// in to a source again with the app it keeps. The fields keep what was typed until the dialog
// closes, so a sign-in that stops goes back to the form with them.
//
// A soundcloudDialog holds no lock, so only the update loop may use it. Its calls run outside
// the loop and hand their outcome back as messages for land. The link stops listening as the
// dialog closes, however it closes.
type soundcloudDialog struct {
	// ctx bounds the dialog's calls and ends as the dialog closes.
	ctx context.Context //nolint:containedctx // The calls stop on their own when the dialog closes.
	// stop ends ctx.
	stop context.CancelFunc
	// cancel stops the wait for approval, or is nil while none runs.
	cancel context.CancelFunc
	// adder starts the sign-in and adds the source.
	adder soundcloudAdder
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// link is the sign-in, or nil before it started.
	link *soundcloud.Link
	// source is the source a sign-in again is for, or nil for an add.
	source *Source
	// title is the dialog's title.
	title string
	// status is the status line.
	status form.Status
	// id is the client ID.
	id form.Input
	// secret is the client secret, masked.
	secret form.Input
	// address is the address the browser ended on, as the user pastes it, masked, since it holds
	// the sign-in's one-time code.
	address form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the starts and the waits, so the outcome of one the dialog no longer waits
	// for is dropped.
	gen uint64
	// pastes numbers the pastes, so the outcome of one the dialog no longer waits for is
	// dropped.
	pastes uint64
	// phase is where the sign-in stands.
	phase soundcloudPhase
	// starting reports whether the start of the sign-in is in flight.
	starting bool
	// waiting reports whether the wait for approval, and the add after it, is in flight.
	waiting bool
	// pasting reports whether a pasted address is being checked and traded.
	pasting bool
}

// soundcloudStartedMsg delivers the outcome of starting a SoundCloud sign-in.
type soundcloudStartedMsg struct {
	// err is the failure, or nil.
	err error
	// link is the sign-in, or nil when it did not start.
	link *soundcloud.Link
	// owner is the dialog that asked.
	owner *soundcloudDialog
	// gen is the call's number.
	gen uint64
}

// soundcloudPastedMsg delivers the outcome of a pasted address.
type soundcloudPastedMsg struct {
	// err is the failure, or nil once the sign-in is approved.
	err error
	// owner is the dialog that asked.
	owner *soundcloudDialog
	// gen is the paste's number.
	gen uint64
}

// soundcloudAddedMsg delivers the outcome of adding a SoundCloud source, or of signing in to one
// again. A source added or signed in to changes the sources whether its dialog still shows or
// not.
type soundcloudAddedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner *soundcloudDialog
	// src is the source the TUI lists.
	src Source
	// gen is the call's number.
	gen uint64
	// relinked reports whether the user signed in to a source already added.
	relinked bool
}

// Phases of the SoundCloud dialog.
const (
	// soundcloudForm asks for the app.
	soundcloudForm soundcloudPhase = iota + 1
	// soundcloudAuthorize waits for the user to allow gofi.
	soundcloudAuthorize
)

// Controls of the Add SoundCloud dialog's form, in focus order.
const (
	// soundcloudIDControl is the Client ID field.
	soundcloudIDControl = iota
	// soundcloudSecretControl is the Client secret field.
	soundcloudSecretControl
	// soundcloudCancelControl is the Cancel button.
	soundcloudCancelControl
	// soundcloudAddControl is the Add source button.
	soundcloudAddControl
	// soundcloudFormControls is how many controls of the form take focus.
	soundcloudFormControls
)

// Controls of the SoundCloud dialog while the sign-in waits, in focus order.
const (
	// soundcloudAddressControl is the field the browser's address is pasted in.
	soundcloudAddressControl = iota
	// soundcloudCopyControl is the Copy link button.
	soundcloudCopyControl
	// soundcloudWaitCancelControl is the Cancel button.
	soundcloudWaitCancelControl
	// soundcloudWaitControls is how many controls take focus while the sign-in waits.
	soundcloudWaitControls
)

// The SoundCloud dialog is a flow dialog, and its calls are outcomes of its own.
var (
	_ dialog.Dialog    = (*soundcloudDialog)(nil)
	_ dialog.GapLister = (*soundcloudDialog)(nil)
	_ outcome          = soundcloudStartedMsg{}
	_ outcome          = soundcloudPastedMsg{}
	_ outcome          = soundcloudAddedMsg{}
)

// newSoundCloudDialog returns the Add SoundCloud dialog with empty fields and the focus on the
// client ID.
//
// Parameters:
//   - parent: the context the dialog's calls derive from.
//   - adder: starts the sign-in and adds the source.
//   - run: turns work into a command that runs outside the update loop.
//
// Returns:
//   - *soundcloudDialog: the dialog.
func newSoundCloudDialog(parent context.Context, adder soundcloudAdder, run runFunc) *soundcloudDialog {
	ctx, stop := context.WithCancel(parent)

	return &soundcloudDialog{
		ctx: ctx, stop: stop, cancel: nil, adder: adder, run: run, link: nil, source: nil, title: soundcloudTitle,
		status: form.Status{Text: "", Tone: form.ToneNone}, id: form.NewInput(""), secret: form.NewMaskedInput(),
		address: form.NewMaskedInput(), focus: form.Focus{At: soundcloudIDControl, Count: soundcloudFormControls},
		gen:    0,
		pastes: 0, phase: soundcloudForm, starting: false, waiting: false, pasting: false,
	}
}

// newSoundCloudSignIn returns the dialog that signs in to a SoundCloud source again: the step
// that waits for the user to allow gofi, titled Sign in to and the source's name, which starts
// the sign-in with the app the source keeps as it opens.
//
// Parameters:
//   - parent: the context the dialog's calls derive from.
//   - adder: starts the sign-in and keeps it.
//   - run: turns work into a command that runs outside the update loop.
//   - src: the source.
//
// Returns:
//   - *soundcloudDialog: the dialog.
func newSoundCloudSignIn(parent context.Context, adder soundcloudAdder, run runFunc, src *Source) *soundcloudDialog {
	open := newSoundCloudDialog(parent, adder, run)
	kept := *src

	open.source, open.title, open.phase = &kept, signInDialogTitle(src.Name), soundcloudAuthorize
	open.focus = form.Focus{At: soundcloudAddressControl, Count: soundcloudWaitControls}

	return open
}

// call returns the dialog that asked for the start, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m soundcloudStartedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for the paste, and the paste's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the paste's number.
func (m soundcloudPastedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for the add, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m soundcloudAddedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// Key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter
// presses the control in focus, esc closes the dialog, as Cancel does, and every other key edits
// the field in focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *soundcloudDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	default:
		if field := d.field(); field != nil && !field.CursorKey(key) && field.Edit(key, text) {
			d.edited()
		}

		return nil, false
	}
}

// Land takes in the outcome of the dialog's calls: the started sign-in, which then waits for the
// user, a pasted address, and the source added or signed in to. An outcome the dialog no longer
// waits for is dropped, and a sign-in that started for it stops listening.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the wait, or nil.
//   - bool: whether the dialog closed, because the source was added or signed in to.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *soundcloudDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	gen := d.gen
	if _, pasted := msg.(soundcloudPastedMsg); pasted {
		gen = d.pastes
	}

	current, mine := claim(d, gen, msg)
	if !current {
		if started, isStart := msg.(soundcloudStartedMsg); mine && isStart && started.link != nil {
			_ = started.link.Close()
		}

		return nil, false, mine
	}

	switch msg := msg.(type) {
	case soundcloudStartedMsg:
		return d.started(&msg), false, true
	case soundcloudPastedMsg:
		return d.pasted(&msg), false, true
	case soundcloudAddedMsg:
		return nil, d.added(&msg), true
	default:
		return nil, false, false
	}
}

// Paste puts pasted text into the field in focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *soundcloudDialog) Paste(text string) tea.Cmd {
	if field := d.field(); field != nil {
		field.Insert(text)
		d.edited()
	}

	return nil
}

// Release wipes the fields, stops the dialog's calls, and stops listening for the browser, as the
// dialog closes.
func (d *soundcloudDialog) Release() {
	d.id.Wipe()
	d.secret.Wipe()
	d.address.Wipe()
	d.stopWait()
	d.stop()

	if d.link != nil {
		_ = d.link.Close()

		d.link = nil
	}
}

// edited clears a failure once a field changes, and leaves a call in flight or the wait's
// status as it is.
func (d *soundcloudDialog) edited() {
	if d.status.Tone == form.ToneFailed {
		d.status = d.restingStatus()
	}
}

// field returns the field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a button has focus.
func (d *soundcloudDialog) field() *form.Input {
	switch {
	case d.phase == soundcloudAuthorize && d.focus.At == soundcloudAddressControl:
		return &d.address
	case d.phase == soundcloudAuthorize:
		return nil
	case d.focus.At == soundcloudIDControl:
		return &d.id
	case d.focus.At == soundcloudSecretControl:
		return &d.secret
	default:
		return nil
	}
}

// press presses the control in focus. In the form, enter on the client ID moves on, and the
// client secret and Add source start the sign-in. While it waits, enter on the address pastes it,
// and Copy link copies the link to SoundCloud's sign-in page to the clipboard. Cancel closes the
// dialog.
//
// Returns:
//   - tea.Cmd: the start, the paste or the copy, or nil.
//   - bool: whether the dialog closed.
func (d *soundcloudDialog) press() (tea.Cmd, bool) {
	if d.phase == soundcloudAuthorize {
		switch d.focus.At {
		case soundcloudAddressControl:
			return d.pasteAddress(), false
		case soundcloudCopyControl:
			if d.link == nil {
				return nil, false
			}

			return tea.SetClipboard(d.link.URL()), false
		default:
			return nil, true
		}
	}

	switch d.focus.At {
	case soundcloudIDControl:
		d.focus.Next()

		return nil, false
	case soundcloudCancelControl:
		return nil, true
	default:
		return d.start(), false
	}
}
