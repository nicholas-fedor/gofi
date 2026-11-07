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

	d := New(boardFlow, RetryControl, WordsFor("linux"))

	assert.Equal(t, form.Status{Text: noSecretServiceCopy, Tone: form.ToneFailed}, d.Status())
	assert.Equal(t, RetryControl, d.Choice())
	assert.Equal(t, RetryControl, d.focus.At)
	assert.Equal(t, SkipControl, New(boardFlow, 9, d.words).Choice(), "a choice past the last is the last")
	assert.Equal(t, FileControl, New(boardFlow, -1, d.words).Choice(), "a choice before the first is the first")

	_, closed, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, closed)
	assert.False(t, ok)

	d.Release()
}

// TestNewFailed covers the dialog that comes back for a secrets file that did not open: the
// encrypted file picked, and the first line saying why the file did not open.
func TestNewFailed(t *testing.T) {
	t.Parallel()

	d := NewFailed(boardFlow, WordsFor("linux"), secrets.ErrLocked)

	assert.Equal(t, FileControl, d.Choice())
	assert.Equal(t, status.Failed(secrets.ErrLocked), d.Status())
}
