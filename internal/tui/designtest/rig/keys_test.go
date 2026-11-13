// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestKeyPress covers each kind of key name reading back as itself: the keys that type text, the
// named keys, space and the keys pressed with ctrl or shift. A name of more than one character
// that names no key, alone or after a modifier, gives no press.
func TestKeyPress(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		"a", "?", "G", "é", "enter", "esc", "tab", "backspace", "delete", "up", "down", "left", "right", "home",
		"end", "pgup", "pgdown", "space", "ctrl+r", "ctrl+s", "shift+q", "shift+left", "shift+tab",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			press, ok := keyPress(name)
			assert.True(t, ok)
			assert.Equal(t, name, press.String())
		})
	}

	for _, name := range []string{"", "del", "ctrl+del", "shift+"} {
		t.Run("unknown "+name, func(t *testing.T) {
			t.Parallel()

			_, ok := keyPress(name)
			assert.False(t, ok)
		})
	}
}
