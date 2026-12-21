// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package results

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestTop covers the first line a panel shows.
//
// A window that keeps the cursor's line in view is clamped to a full panel. A cursor on the first
// line or on no line gives the top, and so does an unknown height. A window a scrollbar or the
// wheel moved stays where it is, within the lines there are.
func TestTop(t *testing.T) {
	t.Parallel()

	// tests lists each position and the first line it gives.
	tests := []struct {
		// name names the case.
		name string
		// offset is the list's first line, and free whether a scrollbar or the wheel moved it.
		offset int
		free   bool
		// at, rows, and count are the arguments.
		at, rows, count int
		// want is the first line.
		want int
	}{
		{name: "below the panel", offset: 0, at: 20, rows: 15, count: 22, want: 6},
		{name: "inside the panel", offset: 6, at: 10, rows: 15, count: 22, want: 6},
		{name: "above the panel", offset: 6, at: 3, rows: 15, count: 22, want: 3},
		{name: "clamped to a full panel", offset: 10, at: 12, rows: 15, count: 22, want: 7},
		{name: "first line", offset: 6, at: 0, rows: 15, count: 22, want: 0},
		{name: "no line", offset: 6, at: -1, rows: 15, count: 22, want: 0},
		{name: "unknown height", offset: 6, at: 10, rows: 0, count: 22, want: 0},
		{name: "a free window away from the cursor", offset: 3, free: true, at: 20, rows: 15, count: 22, want: 3},
		{name: "a free window with no line", offset: 4, free: true, at: -1, rows: 15, count: 22, want: 4},
		{name: "a free window past the end", offset: 10, free: true, at: 2, rows: 15, count: 22, want: 7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := &List{offset: tt.offset, free: tt.free}

			assert.Equal(t, tt.want, l.top(tt.count, tt.at, tt.rows))
		})
	}
}

// TestScrollWindow covers one source's 22 lines in a panel 15 lines tall:
//   - the wheel scrolls 3 lines a step and leaves the cursor on its result.
//   - the results' scrollbar shows the window it is moved to, kept within the lines.
//   - another list's scrollbar is left to the caller.
//   - a click keeps the lines that show where they are.
//   - a key that moves the cursor brings it back into view.
func TestScrollWindow(t *testing.T) {
	t.Parallel()

	l := singleList(t, 15)
	picked, ok := l.Selected()
	require.True(t, ok)

	l.Wheel(keymap.Down)
	assert.Equal(t, 3, l.offset)

	now, _ := l.Selected()
	assert.Equal(t, picked, now, "the cursor stays on its result")

	assert.True(t, l.ScrollTo(scrollbar.To{ID: listBar{}, First: 100, Visible: 15}))
	assert.Equal(t, 7, l.offset, "the last of 22 lines ends the panel")

	assert.False(t, l.ScrollTo(scrollbar.To{ID: "another list", First: 0, Visible: 15}))
	assert.Equal(t, 7, l.offset)

	lines, _ := l.frame(15)
	line := lines[10]
	l.Select(RowKey{Key: l.groups[line.group].Source.Key, Kind: line.kind, Index: line.index})
	assert.Equal(t, 7, l.offset, "a click keeps the lines where they are")

	l.Wheel(keymap.Down)
	l.Move(keymap.Down)

	lines, at := l.frame(15)
	first := l.top(len(lines), at, 15)
	assert.LessOrEqual(t, first, at)
	assert.Greater(t, first+15, at, "the cursor's line shows again")
}
