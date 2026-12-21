// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrollbar

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// barID names the bar the tests draw.
type barID struct{}

// TestColumn covers the bar's column, which is the last of the area and as tall as it.
func TestColumn(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: 4, Row: 2, Width: 30, Height: 12}

	assert.Equal(t, layout.Rect{Col: 33, Row: 2, Width: 1, Height: 12}, Column(&area))
}

// TestDraw covers a list that has more rows than show. The track runs the whole column in
// surface-alt. The thumb covers its share in the accent while the panel has the focus and dim
// otherwise. The bar is marked as a zone that has the list's window.
func TestDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	track := layout.Rect{Col: 2, Row: 1, Width: 1, Height: 10}

	cv := canvas.New(4, 12, pal.Base)
	Draw(cv, &Bar{ID: barID{}, Track: track, First: 50, Visible: 10, Total: 100, Focused: true}, pal)

	rows := strings.Split(cv.Plain(), "\n")
	for row := range 10 {
		assert.Equal(t, "▐", string([]rune(rows[1+row])[2]), "row %d", row)
	}

	assert.Equal(t, pal.Theme.Color(theme.SurfaceAlt), cv.StyleAt(2, 1).FG, "the track")
	assert.Equal(t, pal.Accent, cv.StyleAt(2, 5), "the thumb, at its share of the track")
	assert.Equal(t, pal.Accent, cv.StyleAt(2, 6))
	assert.Equal(t, pal.Theme.Color(theme.SurfaceAlt), cv.StyleAt(2, 7).FG)

	zone, ok := cv.Zones().At(2, 4)
	require.True(t, ok)
	assert.Equal(t, Zone{ID: barID{}, First: 50, Visible: 10, Total: 100}, zone.Tag)
	assert.Equal(t, track, zone.Cells)

	blurred := canvas.New(4, 12, pal.Base)
	Draw(blurred, &Bar{ID: barID{}, Track: track, First: 50, Visible: 10, Total: 100, Focused: false}, pal)
	assert.Equal(t, pal.Dim, blurred.StyleAt(2, 5), "the thumb of a panel without the focus")
}

// TestDrawFits covers the lists that draw no bar, which are one whose rows all show and one whose
// bar has no cells.
func TestDrawFits(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

	for _, bar := range []Bar{
		{ID: barID{}, Track: layout.Rect{Col: 0, Row: 0, Width: 1, Height: 5}, First: 0, Visible: 5, Total: 5},
		{ID: barID{}, Track: layout.Rect{Col: 0, Row: 0, Width: 1, Height: 0}, First: 0, Visible: 5, Total: 50},
	} {
		cv := canvas.New(2, 6, pal.Base)
		Draw(cv, &bar, pal)
		assert.NotContains(t, cv.Plain(), "▐")
		assert.Empty(t, cv.Zones())
	}
}

// TestThumb covers the thumb's size and place. Its share of the track is at least 2 cells and at
// most the whole track. It is at the top for the first window, at the bottom for the last, and in
// whole cells between them.
func TestThumb(t *testing.T) {
	t.Parallel()

	// tests lists each window and the thumb it gives.
	tests := []struct {
		// name names the case.
		name string
		// height, first, visible, and total are the track's cells and the list's window.
		height, first, visible, total int
		// top and length are the thumb.
		top, length int
	}{
		{name: "half shows", height: 10, first: 0, visible: 50, total: 100, top: 0, length: 5},
		{name: "half shows, at the end", height: 10, first: 50, visible: 50, total: 100, top: 5, length: 5},
		{name: "a long list keeps 2 cells", height: 25, first: 0, visible: 25, total: 1046, top: 0, length: 2},
		{name: "the last window", height: 25, first: 1021, visible: 25, total: 1046, top: 23, length: 2},
		{name: "the middle", height: 25, first: 510, visible: 25, total: 1046, top: 11, length: 2},
		{name: "past the end", height: 25, first: 5000, visible: 25, total: 1046, top: 23, length: 2},
		{name: "a short track", height: 1, first: 3, visible: 1, total: 10, top: 0, length: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			top, length := thumb(tt.height, tt.first, tt.visible, tt.total)
			assert.Equal(t, tt.top, top, "top")
			assert.Equal(t, tt.length, length, "length")
		})
	}
}

// TestFirstAt covers the window a thumb's place gives. The top gives the first window and the
// bottom the last. Every place between them gives back the first row that puts the thumb there.
//
// A place in pixels, 20 to a row, gives the same windows at whole rows and others between them.
func TestFirstAt(t *testing.T) {
	t.Parallel()

	zone := Zone{ID: barID{}, First: 0, Visible: 25, Total: 1046}

	assert.Equal(t, 0, firstAt(&zone, 25, -3, 1), "above the track")
	assert.Equal(t, 1021, firstAt(&zone, 25, 23, 1), "the bottom")
	assert.Equal(t, 1021, firstAt(&zone, 25, 40, 1), "below the track")

	for top := range 24 {
		first := firstAt(&zone, 25, top, 1)
		got, _ := thumb(25, first, zone.Visible, zone.Total)
		assert.Equal(t, top, got, "top %d", top)
		assert.Equal(t, first, firstAt(&zone, 25, top*20, 20), "top %d in pixels", top)
	}

	assert.Equal(t, 22, firstAt(&zone, 25, 10, 20), "half a row down")
	assert.Equal(t, 0, firstAt(&Zone{ID: barID{}, First: 0, Visible: 9, Total: 10}, 1, 0, 1), "no room to move")
}
