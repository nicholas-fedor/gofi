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

// Words are the No keyring available dialog's Words for the OS's own keyring.
type Words struct {
	// Status is the dialog's first line, which says no keyring answers.
	Status string
	// RetryNote names the keyrings the retry choice asks the user to unlock.
	RetryNote string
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

// The OSes whose keyrings have words of their own, as [runtime.GOOS] names them.
const (
	// goosMac is macOS.
	goosMac = "darwin"
	// goosWindows is Windows.
	goosWindows = "windows"
)

// The board's words, for Linux and the other Unix systems.
const (
	// noSecretServiceCopy is the status line when no keyring answers.
	noSecretServiceCopy = "No Secret Service on this session."
	// retryKeyringNote describes the retry choice.
	retryKeyringNote = "gnome-keyring, KWallet or KeePassXC"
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

// newFailed returns the dialog for a flow whose secrets file did not open, with the encrypted
// file picked and its status line saying why the file did not open.
//
// Parameters:
//   - flow: the flow that opens once credentials have somewhere to go.
//   - words: the OS's words.
//   - err: why the secrets file did not open.
//
// Returns:
//   - *Dialog[F]: the dialog.
func newFailed[F any](flow F, words Words, err error) *Dialog[F] {
	failed := New(flow, FileControl, words)

	failed.status = status.Failed(err)

	return failed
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

// WordsFor returns the dialog's words for an OS:
//   - the Secret Service and the keyrings that offer it on Linux and the other Unix systems, as
//     the board says.
//   - the Keychain on macOS.
//   - the Credential Manager on Windows.
//
// Parameters:
//   - goos: the OS, as [runtime.GOOS] names it.
//
// Returns:
//   - Words: the words.
func WordsFor(goos string) Words {
	switch goos {
	case goosMac:
		return Words{Status: "No Keychain on this session.", RetryNote: "Keychain Access"}
	case goosWindows:
		return Words{Status: "No Credential Manager on this session.", RetryNote: "Windows Credential Manager"}
	default:
		return Words{Status: noSecretServiceCopy, RetryNote: retryKeyringNote}
	}
}
