// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keymap

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestEditEntries covers the help entries of a list the user edits in its own order. K and J move
// the row, with their shifted names, and x removes it.
func TestEditEntries(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []Entry{
		{Caps: "K J", Text: "move", Keys: []string{"K", "J", "shift+k", "shift+j"}},
		{Caps: "x", Text: "remove", Keys: []string{"x"}},
	}, EditEntries())
}

// TestQuits covers the keys that quit past an open menu. Esc, ctrl+r, and ctrl+s do
// not quit.
func TestQuits(t *testing.T) {
	t.Parallel()

	// tests maps each key to whether it quits.
	tests := map[string]bool{
		Close: true, QuitGofi: true, QuitGofiShift: true, Quit: true,
		Esc: false, Refresh: false, SourceMenu: false,
	}

	for key, want := range tests {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, Quits(key))
		})
	}
}
