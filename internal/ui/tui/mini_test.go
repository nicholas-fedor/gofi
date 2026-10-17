// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestTooSmall covers sizes below the smallest player drawing the too small notice, and 30x5
// drawing the player.
func TestTooSmall(t *testing.T) {
	t.Parallel()

	st := designState()

	for _, size := range [][2]int{{29, 24}, {80, 4}, {10, 2}} {
		got := render(size[0], size[1], &st, &view{}, gofiPalette(t)).Plain()
		assert.True(t, strings.HasPrefix(got, " gofi"), "%v", size)
	}

	got := render(30, 5, &st, &view{}, gofiPalette(t)).Plain()
	assert.Contains(t, got, "Dissolved Girl", "30x5 is the smallest player")
}

// TestCursorRowUsesSelectionColors covers the up next row under the cursor getting the
// selection background and the other rows not.
func TestCursorRowUsesSelectionColors(t *testing.T) {
	t.Parallel()

	st := designState()
	p := gofiPalette(t)

	out := render(37, 12, &st, &view{cursor: 1}, p).Render()
	rows := strings.Split(out, "\n")

	assert.Contains(t, rows[3], "48;2;31;74;83", "the second up next row is the cursor row")
	assert.NotContains(t, rows[2], "48;2;31;74;83")
}

// TestMiniLayouts covers each mini structure at sizes the boards do not show: the plain glyph
// until the window has room for the box and a queue row, the info block from 60 columns, and
// the short player below 8 rows at any width.
func TestMiniLayouts(t *testing.T) {
	t.Parallel()

	st := designState()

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

			got := renderRows(t, tt.width, tt.height, &st)

			for y, want := range tt.wants {
				assert.Equal(t, want, got[y], "row %d", y)
			}
		})
	}
}

// TestPlayerInset covers the player lining up under the divider label from 80 columns.
func TestPlayerInset(t *testing.T) {
	t.Parallel()

	assert.Equal(t, layout.Margin, playerInset(labelMinWidth-1))
	assert.Equal(t, labelInset, playerInset(labelMinWidth))
}
