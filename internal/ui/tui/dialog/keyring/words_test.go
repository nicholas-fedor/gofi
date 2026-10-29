// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestWordsFor covers each OS's words for its keyring:
//   - the board's Secret Service words on Linux and the other Unix systems.
//   - the Keychain on macOS.
//   - the Credential Manager on Windows.
//
// It also covers the dialog drawing the OS's note under the retry choice.
func TestWordsFor(t *testing.T) {
	t.Parallel()

	// tests lists each OS with its words.
	tests := []struct {
		// goos is the OS, as runtime.GOOS names it.
		goos string
		// want are its words.
		want Words
	}{
		{goos: "linux", want: Words{Status: noSecretServiceCopy, RetryNote: retryKeyringNote}},
		{goos: "freebsd", want: Words{Status: noSecretServiceCopy, RetryNote: retryKeyringNote}},
		{goos: "darwin", want: Words{Status: "No Keychain on this session.", RetryNote: "Keychain Access"}},
		{
			goos: "windows",
			want: Words{Status: "No Credential Manager on this session.", RetryNote: "Windows Credential Manager"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, WordsFor(tt.goos))

			d := New(boardFlow, FileControl, WordsFor(tt.goos))
			_, rows := drawnKeyring(t, d)

			assert.Contains(t, rows[8], "× "+tt.want.Status)
			assert.Contains(t, rows[15], tt.want.RetryNote)
		})
	}
}
