// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

// keyringWords are the No keyring available dialog's words for the OS's own keyring.
type keyringWords struct {
	// status is the dialog's first line, which says no keyring answers.
	status string
	// retryNote names the keyrings the retry choice asks the user to unlock.
	retryNote string
}

// The OSes whose keyrings have words of their own, as [runtime.GOOS] names them.
const (
	// goosMac is macOS.
	goosMac = "darwin"
	// goosWindows is Windows.
	goosWindows = "windows"
)

// keyringWordsFor returns the dialog's words for an OS: the Secret Service and the keyrings that
// offer it on Linux and the other Unix systems, as the board says, the Keychain on macOS, and
// the Credential Manager on Windows.
//
// Parameters:
//   - goos: the OS, as [runtime.GOOS] names it.
//
// Returns:
//   - keyringWords: the words.
func keyringWordsFor(goos string) keyringWords {
	switch goos {
	case goosMac:
		return keyringWords{status: "No Keychain on this session.", retryNote: "Keychain Access"}
	case goosWindows:
		return keyringWords{status: "No Credential Manager on this session.", retryNote: "Windows Credential Manager"}
	default:
		return keyringWords{status: noSecretServiceCopy, retryNote: retryKeyringNote}
	}
}
