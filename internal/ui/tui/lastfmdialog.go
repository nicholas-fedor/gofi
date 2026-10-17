// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// lastfmPhase is where the Link Last.fm dialog's sign-in stands.
type lastfmPhase int

// lastfmDialog is the Link Last.fm dialog: the user's own API key and shared secret, masked,
// then the page where the user allows gofi while the sign-in waits for it, and the account it
// linked. The API account leaves its fields as the sign-in starts, and stays inside the link
// until the sign-in is stored or the dialog closes. The wait stops when the dialog closes.
//
// A lastfmDialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for land.
type lastfmDialog struct {
	// parent is the context the wait derives from.
	parent context.Context //nolint:containedctx // The wait stops on its own when the dialog closes.
	// linker starts the sign-in and waits for it.
	linker ScrobbleLinker
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// cancel stops the wait, or is nil while none runs.
	cancel context.CancelFunc
	// link is the sign-in, or nil before Last.fm gave a token.
	link *scrobble.LastfmLink
	// user is the account linked, once the sign-in is stored.
	user string
	// status is the status line.
	status form.Status
	// apiKey is the API key, masked.
	apiKey form.Input
	// secret is the shared secret, masked.
	secret form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// phase is where the sign-in stands.
	phase lastfmPhase
	// starting reports whether the start of the sign-in is in flight.
	starting bool
}

// lastfmStartedMsg delivers the outcome of starting a Last.fm sign-in.
type lastfmStartedMsg struct {
	// err is the failure, or nil.
	err error
	// link is the sign-in.
	link *scrobble.LastfmLink
	// owner is the dialog that asked.
	owner *lastfmDialog
	// gen is the call's number.
	gen uint64
}

// lastfmLinkedMsg delivers the outcome of the wait for a Last.fm sign-in.
type lastfmLinkedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner *lastfmDialog
	// user is the account linked.
	user string
	// gen is the call's number.
	gen uint64
}

// Phases of the Link Last.fm dialog.
const (
	// lastfmForm asks for the API account.
	lastfmForm lastfmPhase = iota + 1
	// lastfmWaiting waits for the user to allow gofi.
	lastfmWaiting
	// lastfmDone names the account linked.
	lastfmDone
)

// Controls of the Link Last.fm dialog's form, in focus order. While the sign-in waits, Copy
// link and Cancel take focus, and once it is done, Done alone.
const (
	// lastfmKeyControl is the API key field.
	lastfmKeyControl = iota
	// lastfmSecretControl is the Shared secret field.
	lastfmSecretControl
	// lastfmCancelControl is the Cancel button.
	lastfmCancelControl
	// lastfmContinueControl is the Continue button.
	lastfmContinueControl
	// lastfmFormControls is how many controls of the form take focus.
	lastfmFormControls
)

// Controls of the Link Last.fm dialog while the sign-in waits, in focus order.
const (
	// lastfmCopyControl is the Copy link button.
	lastfmCopyControl = iota
	// lastfmWaitCancelControl is the Cancel button.
	lastfmWaitCancelControl
	// lastfmWaitControls is how many controls take focus while the sign-in waits.
	lastfmWaitControls
)

// Copy of the Link Last.fm dialog, from its boards.
const (
	// lastfmTitle is the dialog's title.
	lastfmTitle = "Link Last.fm"
	// lastfmAccountLeadCopy comes before the page that creates an API account.
	lastfmAccountLeadCopy = "Create an API account at "
	// lastfmAccountPageCopy is the page that creates an API account.
	lastfmAccountPageCopy = "last.fm/api/account/create"
	// apiKeyCopy labels the API key.
	apiKeyCopy = "API key"
	// sharedSecretCopy labels the shared secret.
	sharedSecretCopy = "Shared secret"
	// sharedSecretWhatCopy names the shared secret in the status line of a field left empty.
	sharedSecretWhatCopy = "shared secret"
	// lastfmAuthPageCopy is the page where the user allows gofi, as the line shows it.
	lastfmAuthPageCopy = "last.fm/api/auth"
	// lastfmAllowCopy follows the page where the user allows gofi.
	lastfmAllowCopy = " and allow gofi to scrobble."
	// linkedAsTitleCopy comes before the account linked.
	linkedAsTitleCopy = "Linked as "
	// doneCopy is the button that closes the dialog once the sign-in is done.
	doneCopy = "Done"
	// wrongAPIAccountCopy is the status line of a refused API account.
	wrongAPIAccountCopy = "Wrong API key or shared secret"
	// notAllowedCopy is the status line of a sign-in the user did not allow in time.
	notAllowedCopy = "Last.fm did not allow gofi in time"
)

// The Link Last.fm dialog is a flow dialog, and its calls are outcomes of its own.
var (
	_ dialog.Dialog    = (*lastfmDialog)(nil)
	_ dialog.GapLister = (*lastfmDialog)(nil)
	_ dialog.Outcome   = lastfmStartedMsg{}
	_ dialog.Outcome   = lastfmLinkedMsg{}
)

// newLastfmDialog returns the dialog with empty fields and the focus on the API key.
//
// Parameters:
//   - parent: the context the wait derives from.
//   - linker: starts the sign-in and waits for it.
//   - run: turns work into a command that runs outside the update loop.
//
// Returns:
//   - *lastfmDialog: the dialog.
func newLastfmDialog(parent context.Context, linker ScrobbleLinker, run runFunc) *lastfmDialog {
	return &lastfmDialog{
		parent: parent, linker: linker, run: run, cancel: nil, link: nil, user: "",
		status: form.Status{Text: "", Tone: form.ToneNone}, apiKey: form.NewMaskedInput(),
		secret: form.NewMaskedInput(),
		focus:  form.Focus{At: lastfmKeyControl, Count: lastfmFormControls}, gen: 0, phase: lastfmForm,
		starting: false,
	}
}

// Call returns the dialog that asked for the start, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m lastfmStartedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for the wait, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m lastfmLinkedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Key handles a key press: the focus keys, enter on the control in focus, esc to close, and
// every other key edits the field in focus while the form shows.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *lastfmDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	default:
		if field := d.field(); field != nil && !field.CursorKey(key) && field.Edit(key, text) {
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
	}
}

// Land takes in the outcome of the dialog's calls: the token, which then waits for the user,
// and the account linked. An outcome the dialog no longer waits for is dropped, and so is a
// wait it stopped itself.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the wait, or the command that tells the Settings view of the link, or nil.
//   - bool: whether the dialog closed, which it never does on its own.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *lastfmDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case lastfmStartedMsg:
		return d.started(&msg), false, true
	case lastfmLinkedMsg:
		return d.linked(&msg), false, true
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
func (d *lastfmDialog) Paste(text string) tea.Cmd {
	if field := d.field(); field != nil {
		field.Insert(text)

		d.status = form.Status{Text: "", Tone: form.ToneNone}
	}

	return nil
}

// Release wipes the fields, stops the wait and drops the sign-in, as the dialog closes.
func (d *lastfmDialog) Release() {
	d.apiKey.Wipe()
	d.secret.Wipe()
	d.stopWait()

	if d.link != nil {
		d.link.Forget()
	}
}

// field returns the field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a button has focus or the form does not show.
func (d *lastfmDialog) field() *form.Input {
	if d.phase != lastfmForm {
		return nil
	}

	switch d.focus.At {
	case lastfmKeyControl:
		return &d.apiKey
	case lastfmSecretControl:
		return &d.secret
	default:
		return nil
	}
}

// press presses the control in focus: in the form, enter on the API key moves on, and the
// shared secret and Continue start the sign-in. While it waits, Copy link copies the page where
// the user allows gofi to the clipboard. Cancel and Done close the dialog.
//
// Returns:
//   - tea.Cmd: the start or the copy, or nil.
//   - bool: whether the dialog closed.
func (d *lastfmDialog) press() (tea.Cmd, bool) {
	switch d.phase {
	case lastfmForm:
		switch d.focus.At {
		case lastfmKeyControl:
			d.focus.Next()

			return nil, false
		case lastfmCancelControl:
			return nil, true
		default:
			return d.start(), false
		}
	case lastfmWaiting:
		if d.focus.At == lastfmCopyControl && d.link != nil {
			return tea.SetClipboard(d.link.Page().Reveal()), false
		}

		return nil, d.focus.At == lastfmWaitCancelControl
	case lastfmDone:
		return nil, true
	default:
		return nil, false
	}
}
