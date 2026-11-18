// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mini

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
)

// TestMiniLayouts covers each mini structure at sizes the boards do not show, with the divider
// row the queue stops above:
//   - the plain glyph until the window has room for the box and a queue row.
//   - the info block from 60 columns.
//   - the short player below 8 rows at any width, with no room for the queue.
func TestMiniLayouts(t *testing.T) {
	t.Parallel()

	st := designtest.State()

	// tests lists a window size with rows it should draw, keyed by row, and the divider row it
	// returns while the window has room for the queue.
	tests := []struct {
		wants         map[int]string
		name          string
		width, height int
		divider       int
		queue         bool
	}{
		{
			name: "44x9 keeps the plain glyph", width: 44, height: 9, divider: 3, queue: true,
			wants: map[int]string{7: "             ⇄   ▏◀  ▐ ▌  ▶▕   ↻     ♪ 72%  "},
		},
		{
			name:  "44x10 boxes the button, draws the mode icons and keeps one queue row",
			width: 44, height: 10, divider: 2, queue: true,
			wants: map[int]string{
				6: "                   ╭─────╮                  ",
				7: "           ⇄   ▏◀  │ ▐ ▌ │  ▶▕  ↻    ♪ 72%  ",
			},
		},
		{
			name: "60x8 sets the info block beside the box", width: 60, height: 8, divider: 2, queue: true,
			wants: map[int]string{
				2: strings.Repeat(style.GlyphRule, 60),
				4: "  Massive Attack   ⇄   ▏◀  │ ▐ ▌ │  ▶▕   ↻   ♪ 72%          ",
				7: strings.Repeat(" ", 60),
			},
		},
		{
			name: "60x7 is too low for the queue", width: 60, height: 7, divider: 0, queue: false,
			wants: map[int]string{
				1: "               Dissolved Girl · Massive Attack              ",
				3: "                     ⇄   ▏◀  ▐ ▌  ▶▕   ↻             ♪ 72%  ",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pal := designtest.Palette(t)
			cv := canvas.New(tt.width, tt.height, pal.Base)
			playing := player.Playing{
				State: &st, Icons: nil, Cover: nil, Source: player.SourceName{}, Mark: "", Cursor: 0,
			}

			divider, queue := Draw(cv, &playing, pal)
			assert.Equal(t, tt.queue, queue)
			assert.Equal(t, tt.divider, divider)

			got := strings.Split(cv.Plain(), "\n")

			for y, want := range tt.wants {
				assert.Equal(t, want, got[y], "row %d", y)
			}
		})
	}
}
