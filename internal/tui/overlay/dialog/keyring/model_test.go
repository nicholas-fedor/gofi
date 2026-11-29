// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestNew covers the dialog as it opens:
//   - its first line says no keyring answers, in the OS's words.
//   - the focus is on the choice it opens with.
//   - a choice past the last opens on the last.
//
// It takes no message, and its release drops nothing.
func TestNew(t *testing.T) {
	t.Parallel()

	d := newNoKeyring(boardFlow, retryControl, wordsFor("linux"))

	assert.Equal(t, form.Status{Text: noSecretServiceCopy, Tone: form.ToneFailed}, d.status)
	assert.Equal(t, retryControl, d.choice)
	assert.Equal(t, retryControl, d.focus.At)
	assert.Equal(t, skipControl, newNoKeyring(boardFlow, 9, d.words).choice, "a choice past the last is the last")
	assert.Equal(t, fileControl, newNoKeyring(boardFlow, -1, d.words).choice, "a choice before the first is the first")

	_, closed, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, closed)
	assert.False(t, ok)

	d.Release()
}

// TestNewFailed covers the dialog that comes back for a secrets file that did not open: the
// encrypted file picked, and the first line saying why the file did not open.
func TestNewFailed(t *testing.T) {
	t.Parallel()

	d := newFailed(boardFlow, wordsFor("linux"), secrets.ErrLocked)

	assert.Equal(t, fileControl, d.choice)
	assert.Equal(t, status.Failed(secrets.ErrLocked), d.status)
}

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
		want osWords
	}{
		{goos: "linux", want: osWords{Status: noSecretServiceCopy, RetryNote: retryKeyringNote}},
		{goos: "freebsd", want: osWords{Status: noSecretServiceCopy, RetryNote: retryKeyringNote}},
		{goos: "darwin", want: osWords{Status: "No Keychain on this session.", RetryNote: "Keychain Access"}},
		{
			goos: "windows",
			want: osWords{Status: "No Credential Manager on this session.", RetryNote: "Windows Credential Manager"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, wordsFor(tt.goos))

			d := newNoKeyring(boardFlow, fileControl, wordsFor(tt.goos))
			_, rows := drawnKeyring(t, d)

			assert.Contains(t, rows[8], "× "+tt.want.Status)
			assert.Contains(t, rows[15], tt.want.RetryNote)
		})
	}
}
