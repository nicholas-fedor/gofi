// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package box

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestDrawBoxFits covers a dialog larger than its area being cut to the area, with its borders on
// the canvas and its title in the top border.
func TestDrawBoxFits(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(30, 8, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: 30, Height: 8}

	box := DrawBox(cv, &area, "Add Navidrome / Subsonic", 64, 17, pal)
	assert.Equal(t, area, box)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "╭─ Add Navidrome / Subsonic ─╮", rows[0])
	assert.True(t, strings.HasPrefix(rows[7], "╰"), rows[7])
}

// TestDrawBoxCenters covers a dialog smaller than its area showing in its middle, with its box
// marked so that Drawn finds it again.
func TestDrawBoxCenters(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(20, 10, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: 20, Height: 10}

	box := DrawBox(cv, &area, "A very long title for the box", 10, 4, pal)
	assert.Equal(t, layout.Rect{Col: 5, Row: 3, Width: 10, Height: 4}, box)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "     ╭─ A v… ─╮     ", rows[3], "the title is cut to the box")

	found, ok := Drawn(cv)
	require.True(t, ok)
	assert.Equal(t, box, found)
}

// TestDrawnNone covers a canvas without a dialog's box.
func TestDrawnNone(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	_, ok := Drawn(canvas.New(4, 4, pal.Base))
	assert.False(t, ok)
}
