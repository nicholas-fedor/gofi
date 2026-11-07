// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
)

// TestNew covers the dialog as it opens: an empty, masked token in focus and no status line.
func TestNew(t *testing.T) {
	t.Parallel()

	d := New(deps(t, nil))

	assert.True(t, d.token.Empty())
	assert.True(t, d.token.Masked())
	assert.Equal(t, TokenControl, d.Focus())
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.Status())
}

// TestDialogLand covers three cases:
//   - a link the dialog no longer waits for is dropped.
//   - a message that is no outcome of its own is left alone.
//   - the token is wiped as the dialog closes.
func TestDialogLand(t *testing.T) {
	t.Parallel()

	d := New(deps(t, nil))
	d.Paste("token")

	d.gen = 3
	_, closed, ok := d.Land(linkedMsg{err: nil, owner: d, gen: 2})
	assert.True(t, ok)
	assert.False(t, closed, "an old link is dropped")

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	d.Release()
	assert.True(t, d.token.Empty())
}
