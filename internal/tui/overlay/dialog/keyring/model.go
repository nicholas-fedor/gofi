// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Dialog is the No keyring available dialog. It shows in place of a flow when the flow needs the
// secrets store and the OS keyring cannot be reached. Credentials never fall back to plaintext.
// The user picks the encrypted secrets file, or unlocks a keyring and tries again. Or the user
// skips the flow, which leaves the server disconnected. F is the TUI's flow, which the dialog
// hands back with the choice.
//
// A Dialog holds no lock, so only the update loop may use it.
type Dialog[F any] struct {
	// flow is the flow that opens once credentials have somewhere to go.
	flow F
	// status is the first line: why the dialog shows, or why the secrets file did not open.
	status form.Status
	// words are the OS's words for its keyring.
	words Words
	// focus is the control in focus. Moving it onto a choice picks the choice.
	focus form.Focus
	// choice is the control of the choice picked.
	choice int
}

// Controls of the No keyring available dialog in focus order. [Dialog.Click] and the dialog's
// [dialog.ControlZone] tags count in this order. The choices come first.
const (
	// FileControl picks the encrypted secrets file.
	FileControl = 0
	// RetryControl picks trying the keyring again.
	RetryControl = 1
	// SkipControl picks skipping the flow.
	SkipControl = 2
	// doctorControl copies the gofi doctor command.
	doctorControl = 3
	// continueControl carries out the choice.
	continueControl = 4
	// choices is how many choices there are, before the buttons.
	choices = 3
	// controls is how many controls take focus.
	controls = 5
)

// The dialog's copy, from its board.
const (
	// title is the dialog's title.
	title = "No keyring available"
	// chooseKeepCopy asks the user to choose.
	chooseKeepCopy = "Choose where to keep credentials:"
	// encryptedFileChoiceCopy names the secrets file choice.
	encryptedFileChoiceCopy = "Encrypted file"
	// encryptedFileNote describes the secrets file choice.
	encryptedFileNote = "Passphrase-protected (age) · asked once per session"
	// retryKeyringCopy names the retry choice.
	retryKeyringCopy = "Unlock a keyring, then retry"
	// skipForNowCopy names the skip choice.
	skipForNowCopy = "Skip for now"
	// skipForNowNote describes the skip choice.
	skipForNowNote = "Source stays disconnected"
	// doctorCopy is the command the gofi doctor button copies.
	doctorCopy = "gofi doctor"
)

// The dialog is an open dialog that names its blank rows.
var (
	_ dialog.Dialog = (*Dialog[any])(nil)
	_ box.GapLister = (*Dialog[any])(nil)
)

// New returns the dialog for a flow, with the focus on its choice. It holds the OS's words for
// its keyring, the first of which says no keyring answers.
//
// Parameters:
//   - flow: the flow that opens once credentials have somewhere to go.
//   - choice: the control of the choice picked as the dialog opens.
//   - words: the OS's words.
//
// Returns:
//   - *Dialog[F]: the dialog.
func New[F any](flow F, choice int, words Words) *Dialog[F] {
	choice = min(max(choice, 0), choices-1)

	return &Dialog[F]{
		flow: flow, status: form.Status{Text: words.Status, Tone: form.ToneFailed}, words: words,
		focus: form.Focus{At: choice, Count: controls}, choice: choice,
	}
}

// NewFailed returns the dialog for a flow whose secrets file did not open, with the encrypted
// file picked and its status line saying why the file did not open.
//
// Parameters:
//   - flow: the flow that opens once credentials have somewhere to go.
//   - words: the OS's words.
//   - err: why the secrets file did not open.
//
// Returns:
//   - *Dialog[F]: the dialog.
func NewFailed[F any](flow F, words Words, err error) *Dialog[F] {
	failed := New(flow, FileControl, words)

	failed.status = status.Failed(err)

	return failed
}

// Choice returns the control of the choice picked.
//
// Returns:
//   - int: [FileControl], [RetryControl] or [SkipControl].
func (d *Dialog[F]) Choice() int {
	return d.choice
}

// Flow returns the flow that opens once credentials have somewhere to go.
//
// Returns:
//   - F: the flow.
//
//nolint:ireturn // F is the TUI's own flow, handed back as it was given.
func (d *Dialog[F]) Flow() F {
	return d.flow
}

// Land takes in nothing, since the dialog makes no calls of its own.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: false, since the dialog never closes on a message.
//   - bool: false, since no message is the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog[F]) Land(tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	return nil, false, false
}

// Release drops nothing, since the dialog holds no credentials.
func (d *Dialog[F]) Release() {}

// Status returns the first line.
//
// Returns:
//   - form.Status: why the dialog shows, or why the secrets file did not open.
func (d *Dialog[F]) Status() form.Status {
	return d.status
}
