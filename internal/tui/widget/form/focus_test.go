// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestFocusRing covers the focus keys:
//   - tab and down move to the next control.
//   - shift+tab and up move to the one before.
//   - both wrap round.
//   - other keys move nothing.
func TestFocusRing(t *testing.T) {
	t.Parallel()

	ring := Focus{At: 0, Count: 3}

	require.True(t, ring.Move(keymap.PrevFocus))
	assert.Equal(t, 2, ring.At)
	require.True(t, ring.Move(keymap.NextFocus))
	assert.Zero(t, ring.At)
	require.True(t, ring.Move(keymap.Down))
	require.True(t, ring.Move(keymap.Down))
	require.True(t, ring.Move(keymap.Up))
	assert.Equal(t, 1, ring.At)
	assert.False(t, ring.Move(keymap.Enter))
}
