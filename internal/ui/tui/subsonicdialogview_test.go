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

// TestSubsonicDialogDraw covers the dialog drawn alone in the middle of the rows above the
// player matching its board cell for cell, the password masked and the Password field in the
// focus colors, with Add source in the accent fill.
func TestSubsonicDialogDraw(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	area := dialogArea(120, 36)
	cv := canvas.New(area.width, area.height, pal.base)
	box := rect{col: 28, row: 6, width: subsonicWidth, height: formHeight(subsonicFields)}

	subsonicBoard(t).draw(cv, &area, pal)

	rows := strings.Split(cv.Plain(), "\n")
	got := make([]string, 0, box.height)

	for _, row := range rows[box.row : box.row+box.height] {
		got = append(got, string([]rune(row)[box.col:box.col+box.width]))
	}

	assert.Equal(t, frameRegion(t, "flow-add-navidrome-120x36.txt", &box), got)
	assert.NotContains(t, cv.Plain(), boardPassword)
	assert.Equal(t, pal.style(theme.BorderFocus, theme.Surface, false), cv.StyleAt(31, 16), "the focused field's line")
	assert.Equal(t, pal.style(theme.Accent, theme.SurfaceAlt, false), cv.StyleAt(44, 15), "the caret")
	assert.Equal(t, pal.style(theme.AccentFg, theme.Accent, true), cv.StyleAt(78, 20), "Add source")
}
