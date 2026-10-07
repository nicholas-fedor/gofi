// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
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
