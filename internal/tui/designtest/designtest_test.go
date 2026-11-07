// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDir covers the boards' directory being found beside the package, wherever the test runs.
func TestDir(t *testing.T) {
	t.Parallel()

	info, err := os.Stat(Dir(t))
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

// TestFrame covers a board's rows being read without the newline after the last one.
func TestFrame(t *testing.T) {
	t.Parallel()

	rows := Frame(t, QueueBoard)

	require.Len(t, rows, 36)
	assert.Len(t, []rune(rows[0]), 120)
	assert.NotEmpty(t, rows[len(rows)-1])
}

// TestRegion covers a region being cut from a board by cells, not bytes, so the box-drawing
// characters count one cell each.
func TestRegion(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: 24, Row: 1, Width: 96, Height: 2}
	region := Region(t, QueueBoard, &area)

	require.Len(t, region, 2)
	assert.Len(t, []rune(region[0]), 96)
	assert.Equal(t, "╭─ Queue", string([]rune(region[0])[:8]))
}

// TestMinSec covers a length built from minutes and seconds.
func TestMinSec(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 6*time.Minute+5*time.Second, MinSec(6, 5))
}

// TestPalette covers the palette being the gofi dark theme's.
func TestPalette(t *testing.T) {
	t.Parallel()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	pal := Palette(t)
	assert.Equal(t, themes[0].Name, pal.Theme.Name)
}
