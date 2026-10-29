// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

// Words are the No keyring available dialog's words for the OS's own keyring.
type Words struct {
	// Status is the dialog's first line, which says no keyring answers.
	Status string
	// RetryNote names the keyrings the retry choice asks the user to unlock.
	RetryNote string
}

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
