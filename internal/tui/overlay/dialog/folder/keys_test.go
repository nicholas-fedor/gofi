// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestDialogKey covers the focus keys and esc and Cancel closing the dialog. It also covers a
// paste reaching the path only while it has focus.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d, _ := folderRig(t)

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Key(keymap.NextFocus, "")
	assert.Equal(t, designtest.Control(t, d, box.CancelCopy), d.entry.Focus.At)

	d.Paste("ignored")
	assert.True(t, d.entry.Input.Empty(), "the paste reaches no button")

	d.Key("x", "x")
	assert.True(t, d.entry.Input.Empty(), "keys on a button type nothing")

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")
}
