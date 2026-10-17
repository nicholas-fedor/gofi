// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// keyringDialog is the No keyring available dialog. It shows when a flow needs the secrets
// store and the OS keyring cannot be reached, in place of the flow, and credentials never fall
// back to plaintext: the user picks the encrypted secrets file, unlocks a keyring and tries
// again, or skips the flow, which leaves the server disconnected.
//
// A keyringDialog holds no lock, so only the update loop may use it.
type keyringDialog struct {
	// status is the first line: why the dialog shows, or why the secrets file did not open.
	status form.Status
	// words are the OS's words for its keyring.
	words keyringWords
	// flow is the flow that opens once credentials have somewhere to go.
	flow serverFlow
	// focus is the control in focus. Moving it onto a choice picks the choice.
	focus form.Focus
	// choice is the control of the choice picked.
	choice int
}

// keyringPickedMsg asks the model to carry out the dialog's choice for its flow.
type keyringPickedMsg struct {
	// flow is the flow that waits for the store.
	flow serverFlow
	// choice is the control of the choice picked.
	choice int
}

// Controls of the No keyring available dialog, in focus order.
const (
	// keyringFileControl picks the encrypted secrets file.
	keyringFileControl = 0
	// keyringRetryControl picks trying the keyring again.
	keyringRetryControl = 1
	// keyringSkipControl picks skipping the flow.
	keyringSkipControl = 2
	// keyringDoctorControl copies the gofi doctor command.
	keyringDoctorControl = 3
	// keyringContinueControl carries out the choice.
	keyringContinueControl = 4
	// keyringChoices is how many choices there are, before the buttons.
	keyringChoices = 3
	// keyringControls is how many controls take focus.
	keyringControls = 5
)

// The dialog's copy, from its board.
const (
	// keyringTitle is the dialog's title.
	keyringTitle = "No keyring available"
	// noSecretServiceCopy is the status line when no keyring answers, on Linux.
	noSecretServiceCopy = "No Secret Service on this session."
	// chooseKeepCopy asks the user to choose.
	chooseKeepCopy = "Choose where to keep credentials:"
	// encryptedFileChoiceCopy names the secrets file choice.
	encryptedFileChoiceCopy = "Encrypted file"
	// encryptedFileNote describes the secrets file choice.
	encryptedFileNote = "Passphrase-protected (age) · asked once per session"
	// retryKeyringCopy names the retry choice.
	retryKeyringCopy = "Unlock a keyring, then retry"
	// retryKeyringNote describes the retry choice, on Linux.
	retryKeyringNote = "gnome-keyring, KWallet or KeePassXC"
	// skipForNowCopy names the skip choice.
	skipForNowCopy = "Skip for now"
	// skipForNowNote describes the skip choice.
	skipForNowNote = "Source stays disconnected"
	// doctorCopy is the command the gofi doctor button copies.
	doctorCopy = "gofi doctor"
	// continueCopy is the button that carries out the choice.
	continueCopy = "Continue"
)

// The dialog is an open dialog that names its blank rows.
var _ dialog.GapLister = (*keyringDialog)(nil)

// newKeyringDialog returns the dialog for a flow, with the focus on its choice and the OS's
// words for its keyring, the first of which says no keyring answers.
//
// Parameters:
//   - flow: the flow that opens once credentials have somewhere to go.
//   - choice: the control of the choice picked as the dialog opens.
//   - words: the OS's words.
//
// Returns:
//   - *keyringDialog: the dialog.
func newKeyringDialog(flow serverFlow, choice int, words keyringWords) *keyringDialog {
	choice = min(max(choice, 0), keyringChoices-1)

	return &keyringDialog{
		status: form.Status{Text: words.status, Tone: form.ToneFailed}, words: words, flow: flow,
		focus: form.Focus{At: choice, Count: keyringControls}, choice: choice,
	}
}

// Key handles a key press: the focus keys, which pick a choice as the focus lands on it, enter
// on the control in focus, and esc, which skips the flow.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *keyringDialog) Key(key, _ string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		if d.focus.At < keyringChoices {
			d.choice = d.focus.At
		}

		return nil, false
	default:
		return nil, false
	}
}

// Land takes in nothing, since the dialog makes no calls of its own.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: false, since the dialog never closes on a message.
//   - bool: false, since no message is the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *keyringDialog) Land(tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	return nil, false, false
}

// Paste ignores pasted text, since the dialog has no field.
//
// Returns:
//   - tea.Cmd: nil.
func (d *keyringDialog) Paste(string) tea.Cmd { return nil }

// Release drops nothing, since the dialog holds no credentials.
func (d *keyringDialog) Release() {}

// press presses the control in focus: gofi doctor copies the command that checks the keyring,
// and a choice or Continue closes the dialog and asks the model to carry out the choice.
//
// Returns:
//   - tea.Cmd: the copy, or the command that delivers a keyringPickedMsg.
//   - bool: whether the dialog closed.
func (d *keyringDialog) press() (tea.Cmd, bool) {
	if d.focus.At == keyringDoctorControl {
		return tea.SetClipboard(doctorCopy), false
	}

	flow, choice := d.flow, d.choice

	return func() tea.Msg { return keyringPickedMsg{flow: flow, choice: choice} }, true
}
