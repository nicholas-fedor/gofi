// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// TestFieldMenuBox covers where a field's menu goes: below the field when the area has room,
// above it when it does not, and as low as the area lets it, cut to the area, when neither side
// has room, always one cell left of the fill and inside the area.
func TestFieldMenuBox(t *testing.T) {
	t.Parallel()

	area := rect{col: 0, row: 0, width: 120, height: 30}

	tests := []struct {
		name    string
		fill    rect
		want    rect
		entries int
	}{
		{
			name: "below", fill: rect{col: 34, row: 15, width: 27, height: 1}, entries: 12,
			want: rect{col: 33, row: 16, width: 13, height: 14},
		},
		{
			name: "above", fill: rect{col: 34, row: 25, width: 27, height: 1}, entries: 12,
			want: rect{col: 33, row: 11, width: 13, height: 14},
		},
		{
			name: "clamped", fill: rect{col: 34, row: 10, width: 27, height: 1}, entries: 40,
			want: rect{col: 33, row: 0, width: 13, height: 30},
		},
		{
			name: "at the right edge", fill: rect{col: 115, row: 2, width: 4, height: 1}, entries: 2,
			want: rect{col: 107, row: 3, width: 13, height: 4},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, fieldMenuBox(&area, &tt.fill, 13, tt.entries))
		})
	}
}

// TestDrawPickerMenu covers a menu as it draws: one cell left of the field, as wide as its widest
// entry and 4 cells more, the entries around the cursor in an area too short for all of them,
// with the names two cells in, the cursor's entry in the selection colors, the dimmed ones in
// text-dim, and nothing in an area with no room.
func TestDrawPickerMenu(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rows := pickerRows{names: []string{"One", "Two", "Three", "Four"}, dimmed: []bool{false, true}, cursor: 3}

	cv := canvas.New(20, 4, pal.base)
	drawPickerMenu(cv, &rect{col: 0, row: 0, width: 20, height: 4}, &rect{col: 2, row: 0, width: 8, height: 1}, &rows,
		pal)

	assert.Equal(t, strings.Join([]string{
		" ╭───────╮          ",
		" │ Three │          ",
		" │ Four  │          ",
		" ╰───────╯          ",
	}, "\n"), cv.Plain())

	rendered := strings.Split(cv.Render(), "\n")
	assert.Equal(t, sgrOf(pal.style(theme.SelectionFg, theme.SelectionBg, true)), styleOf(t, rendered[2], "Four"))

	tall := canvas.New(20, 8, pal.base)
	drawPickerMenu(tall, &rect{col: 0, row: 0, width: 20, height: 8}, &rect{col: 2, row: 0, width: 8, height: 1},
		&rows, pal)
	assert.Equal(t, sgrOf(pal.style(theme.TextDim, theme.Surface, false)), styleOf(t, strings.Split(tall.Render(),
		"\n")[3], "Two"))

	none := canvas.New(20, 4, pal.base)
	drawPickerMenu(none, &rect{col: 0, row: 0, width: 20, height: 1}, &rect{col: 2, row: 0, width: 8, height: 1},
		&rows, pal)
	assert.Equal(t, canvas.New(20, 4, pal.base).Plain(), none.Plain())
}
