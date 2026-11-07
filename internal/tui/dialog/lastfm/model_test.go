// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
)

// TestNew covers the dialog as it opens. The form shows both fields masked and empty, with the
// focus on the API key and no status line.
func TestNew(t *testing.T) {
	t.Parallel()

	d := New(deps(t, nil))

	assert.Equal(t, formPhase, d.phase)
	assert.True(t, d.apiKey.Masked())
	assert.True(t, d.secret.Masked())
	assert.Equal(t, keyControl, d.focus.At)
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.Status())
}

// TestDialogLand covers a call the dialog no longer waits for being dropped, and a message that
// is no outcome of its own being left alone.
func TestDialogLand(t *testing.T) {
	t.Parallel()

	d := New(deps(t, nil))

	d.gen = 4
	_, _, ok := d.Land(linkedMsg{err: nil, owner: d, user: "", gen: 3})
	assert.True(t, ok, "an old call is the dialog's, and is dropped")
	assert.Equal(t, formPhase, d.phase)

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)
}
