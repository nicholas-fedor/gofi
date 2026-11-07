// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// TestCursorRowUsesSelectionColors covers the up next row under the cursor getting the
// selection background and the other rows not.
func TestCursorRowUsesSelectionColors(t *testing.T) {
	t.Parallel()

	st := designtest.State()

	out := shown(t, 37, 12, &st, 1).Render()
	rows := strings.Split(out, "\n")

	assert.Contains(t, rows[3], "48;2;31;74;83", "the second up next row is the cursor row")
	assert.NotContains(t, rows[2], "48;2;31;74;83")
}

// TestMiniLayouts covers each mini structure at sizes the boards do not show: the plain glyph
// until the window has room for the box and a queue row, the info block from 60 columns, and
// the short player below 8 rows at any width.
func TestMiniLayouts(t *testing.T) {
	t.Parallel()

	st := designtest.State()

	// tests lists a window size with rows it should draw, keyed by row.
	tests := []struct {
		name          string
		width, height int
		wants         map[int]string
	}{
		{
			name: "44x9 keeps the plain glyph", width: 44, height: 9,
			wants: map[int]string{7: "             ⇄   ▏◀  ▐ ▌  ▶▕   ↻     ♪ 72%  "},
		},
		{
			name: "44x10 boxes the button, draws the mode icons and keeps one queue row", width: 44, height: 10,
			wants: map[int]string{
				1: "   1 Man Next Door                    5:55  ",
				6: "                   ╭─────╮                  ",
				7: "           ⇄   ▏◀  │ ▐ ▌ │  ▶▕  ↻    ♪ 72%  ",
			},
		},
		{
			name: "60x8 sets the info block beside the box", width: 60, height: 8,
			wants: map[int]string{
				2: strings.Repeat(style.GlyphRule, 60),
				4: "  Massive Attack   ⇄   ▏◀  │ ▐ ▌ │  ▶▕   ↻   ♪ 72%          ",
				7: strings.Repeat(" ", 60),
			},
		},
		{
			name: "60x7 is too low for the queue", width: 60, height: 7,
			wants: map[int]string{
				1: "               Dissolved Girl · Massive Attack              ",
				3: "                     ⇄   ▏◀  ▐ ▌  ▶▕   ↻             ♪ 72%  ",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := shownRows(t, tt.width, tt.height, &st)

			for y, want := range tt.wants {
				assert.Equal(t, want, got[y], "row %d", y)
			}
		})
	}
}
