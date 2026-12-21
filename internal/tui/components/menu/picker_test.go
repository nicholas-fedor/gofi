// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestFieldMenuBox covers where a field's menu goes, which is always one cell left of the fill and
// inside the area:
//   - below the field when the area has room.
//   - above it when it does not.
//   - as low as the area lets it, cut to the area, when neither side has room.
func TestFieldMenuBox(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}

	tests := []struct {
		name    string
		fill    layout.Rect
		want    layout.Rect
		entries int
	}{
		{
			name: "below", fill: layout.Rect{Col: 34, Row: 15, Width: 27, Height: 1}, entries: 12,
			want: layout.Rect{Col: 33, Row: 16, Width: 13, Height: 14},
		},
		{
			name: "above", fill: layout.Rect{Col: 34, Row: 25, Width: 27, Height: 1}, entries: 12,
			want: layout.Rect{Col: 33, Row: 11, Width: 13, Height: 14},
		},
		{
			name: "clamped", fill: layout.Rect{Col: 34, Row: 10, Width: 27, Height: 1}, entries: 40,
			want: layout.Rect{Col: 33, Row: 0, Width: 13, Height: 30},
		},
		{
			name: "at the right edge", fill: layout.Rect{Col: 115, Row: 2, Width: 4, Height: 1}, entries: 2,
			want: layout.Rect{Col: 107, Row: 3, Width: 13, Height: 4},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, pickerBox(&area, &tt.fill, 13, tt.entries))
		})
	}
}

// pickerTag is the tag the tests give a picker menu's box and entries.
type pickerTag struct {
	// index is the entry's place, or -1 for the box.
	index int
}

// TestDrawPicker covers a menu as it draws:
//   - one cell left of the field, as wide as its widest entry and 4 cells more.
//   - the entries around the cursor in an area too short for them all.
//   - the names two cells in.
//   - the cursor's entry in the selection colors.
//   - the dimmed ones in text-dim.
//   - the box and each entry taking clicks with their tags.
//   - nothing in an area with no room.
func TestDrawPicker(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rows := Picker{
		BoxTag: pickerTag{index: -1}, ItemTag: func(index int) any { return pickerTag{index: index} },
		Names: []string{"One", "Two", "Three", "Four"}, Dimmed: []bool{false, true}, Cursor: 3,
	}
	fill := layout.Rect{Col: 2, Row: 0, Width: 8, Height: 1}

	cv := canvas.New(20, 4, pal.Base)
	DrawPicker(cv, &layout.Rect{Col: 0, Row: 0, Width: 20, Height: 4}, &fill, &rows, pal)

	assert.Equal(t, strings.Join([]string{
		" ╭───────╮          ",
		" │ Three │          ",
		" │ Four  │          ",
		" ╰───────╯          ",
	}, "\n"), cv.Plain())
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(3, 2))

	entry, ok := cv.Zones().At(4, 2)
	require.True(t, ok)
	assert.Equal(t, pickerTag{index: 3}, entry.Tag)

	edge, ok := cv.Zones().At(1, 0)
	require.True(t, ok)
	assert.Equal(t, pickerTag{index: -1}, edge.Tag)

	tall := canvas.New(20, 8, pal.Base)
	DrawPicker(tall, &layout.Rect{Col: 0, Row: 0, Width: 20, Height: 8}, &fill, &rows, pal)
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), tall.StyleAt(3, 3), "a dimmed entry")

	none := canvas.New(20, 4, pal.Base)
	DrawPicker(none, &layout.Rect{Col: 0, Row: 0, Width: 20, Height: 1}, &fill, &rows, pal)
	assert.Equal(t, canvas.New(20, 4, pal.Base).Plain(), none.Plain())
}
