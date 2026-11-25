// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cover

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestCoverKeySets covers the keys that close the Now playing and Settings views, and the keys
// that reach the TUI past them.
func TestCoverKeySets(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"1", "6", keymap.Search, keymap.Settings, keymap.NowPlaying, keymap.SourceMenu} {
		assert.True(t, coverLeaves(key), key)
	}

	for _, key := range []string{"a", "j", keymap.Enter, "[", keymap.ViewToggle, keymap.Space} {
		assert.False(t, coverLeaves(key), key)
	}

	for _, key := range []string{keymap.Space, "n", keymap.Left, "shift+right", "-", "m", keymap.Help, "q", keymap.Quit, keymap.Refresh} {
		assert.True(t, coverPasses(key), key)
	}

	for _, key := range []string{"a", "A", "j", keymap.Down, keymap.Enter, "[", "]", keymap.ViewToggle, keymap.Esc} {
		assert.False(t, coverPasses(key), key)
	}
}
