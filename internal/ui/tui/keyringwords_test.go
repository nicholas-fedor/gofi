// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestKeyringWordsFor covers each OS's words for its keyring: the board's Secret Service words
// on Linux and the other Unix systems, the Keychain on macOS and the Credential Manager on
// Windows, and the dialog drawing the OS's note under the retry choice.
func TestKeyringWordsFor(t *testing.T) {
	t.Parallel()

	// tests lists each OS with its words.
	tests := []struct {
		// goos is the OS, as runtime.GOOS names it.
		goos string
		// want are its words.
		want keyringWords
	}{
		{goos: "linux", want: keyringWords{status: noSecretServiceCopy, retryNote: retryKeyringNote}},
		{goos: "freebsd", want: keyringWords{status: noSecretServiceCopy, retryNote: retryKeyringNote}},
		{goos: "darwin", want: keyringWords{status: "No Keychain on this session.", retryNote: "Keychain Access"}},
		{
			goos: "windows",
			want: keyringWords{status: "No Credential Manager on this session.", retryNote: "Windows Credential Manager"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, keyringWordsFor(tt.goos))

			d := newKeyringDialog(serverFlow{key: "", kind: flowPlex}, keyringFileControl, keyringWordsFor(tt.goos))
			_, rows := drawnKeyring(t, d)

			assert.Contains(t, rows[8], "× "+tt.want.status)
			assert.Contains(t, rows[15], tt.want.retryNote)
		})
	}
}
