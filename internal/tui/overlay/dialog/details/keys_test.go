// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestKey covers enter, esc, and q closing the dialog, and other keys and pasted text leaving it
// open.
func TestKey(t *testing.T) {
	t.Parallel()

	asked := boardAsk()
	d := newDialog(&asked, time.Now)

	for _, key := range []string{keymap.Enter, keymap.Esc, keymap.Close} {
		cmd, closed := d.Key(key, "")
		assert.Nil(t, cmd, key)
		assert.True(t, closed, key)
	}

	for _, key := range []string{keymap.Down, keymap.NextFocus, "x"} {
		_, closed := d.Key(key, key)
		assert.False(t, closed, key)
	}

	assert.Nil(t, d.Paste("text"))
}
