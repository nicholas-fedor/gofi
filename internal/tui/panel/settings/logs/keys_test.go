// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logs

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestKey covers the section's keys. The list keys move the cursor, left and right step the filter
// within its ends, and other keys are left to the view.
func TestKey(t *testing.T) {
	t.Parallel()

	s, _ := opened()

	assert.True(t, s.Key(keymap.Down))
	assert.Equal(t, 1, s.list.Cursor)

	assert.True(t, s.Key(keymap.Right))
	assert.Equal(t, FilterAll, s.filter, "All is the last filter")

	assert.True(t, s.Key(keymap.Left))
	assert.Equal(t, FilterWarnings, s.filter)
	assert.Equal(t, 0, s.list.Cursor, "a filter puts the cursor on the newest")

	assert.True(t, s.Key(keymap.ListLeft))
	assert.True(t, s.Key(keymap.Left))
	assert.Equal(t, FilterErrors, s.filter, "Errors is the first filter")

	assert.False(t, s.Key("x"))
}
