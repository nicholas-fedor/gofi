// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestDialogKey covers the dialog's keys:
//   - the focus keys move the focus.
//   - Cancel and esc close the dialog.
//   - an edit clears the status.
//   - a paste reaches the token only while it has focus.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d := New(deps(t, nil))
	d.status = form.Status{Text: "x", Tone: form.ToneFailed}

	d.Key("a", "a")
	assert.Equal(t, form.ToneNone, d.Status().Tone)

	d.Key(keymap.NextFocus, "")
	d.Paste("ignored")
	d.Key("b", "b")
	assert.Equal(t, "a", d.token.Text(), "the paste and the keys reach no button")

	_, closed := d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed)

	_, closed = d.Key("down", "")
	assert.False(t, closed)
}
