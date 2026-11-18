// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sidebar

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestCursorKey covers the list keys moving the cursor within the rows, enter returning the row
// under it, and other keys left to the caller.
func TestCursorKey(t *testing.T) {
	t.Parallel()

	side := boardSidebar()
	targets := side.Targets(36)

	var cursor Cursor

	hit, took := cursor.Key(keymap.Down, targets)
	assert.True(t, took)
	assert.Nil(t, hit, "a move hits no row")
	assert.Equal(t, 1, cursor.At())

	hit, took = cursor.Key(keymap.Enter, targets)
	assert.True(t, took)
	assert.Equal(t, ViewZone{Number: 2}, hit)

	cursor.Key(keymap.Up, targets)
	cursor.Key(keymap.Up, targets)
	assert.Equal(t, 0, cursor.At(), "the cursor stops on the first row")

	cursor.Key(keymap.End, targets)
	assert.Equal(t, len(targets)-1, cursor.At())

	hit, _ = cursor.Key(keymap.Enter, targets)
	assert.Equal(t, SettingsZone{}, hit)

	hit, took = cursor.Key("x", targets)
	assert.False(t, took)
	assert.Nil(t, hit)

	// A cursor below a sidebar that lost rows to a lower window hits the last row.
	hit, _ = cursor.Key(keymap.Enter, targets[:3])
	assert.Equal(t, ViewZone{Number: 3}, hit)
}

// TestCursorOpen covers the cursor starting on the open view's row, and on the first row when no
// row matches.
func TestCursorOpen(t *testing.T) {
	t.Parallel()

	side := boardSidebar()
	targets := side.Targets(36)

	// tests lists the open view with the row the cursor should start on.
	tests := []struct {
		name string
		tab  int
		want int
	}{
		{name: "the open view", tab: 5, want: 4},
		{name: "the SOURCES header", tab: 7, want: 6},
		{name: "no open view", tab: 0, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cursor := Cursor{at: 3}
			cursor.Open(targets, tt.tab)

			assert.Equal(t, tt.want, cursor.At())
		})
	}
}

// TestCursorOpenSettings covers the cursor starting on the Settings row, the last one.
func TestCursorOpenSettings(t *testing.T) {
	t.Parallel()

	side := boardSidebar()
	targets := side.Targets(36)

	var cursor Cursor

	cursor.OpenSettings(targets)
	assert.Equal(t, len(targets)-1, cursor.At())
}
