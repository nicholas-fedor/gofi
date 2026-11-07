// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestSpacedCode covers a code spaced out as the boards show it.
func TestSpacedCode(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "K 7 Q 4", spacedCode("K7Q4"))
	assert.Equal(t, "4 8 2 1 9 3", spacedCode("482193"))
	assert.Empty(t, spacedCode(""))
}

// TestDrawCode covers a code in its box in the middle of the dialog, as the Link Plex board
// draws it. The code is in the accent on the surface.
func TestDrawCode(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := canvas.New(56, 3, pal.Base)
	box := layout.Rect{Col: 0, Row: 0, Width: 56, Height: 3}

	DrawCode(cv, &box, 0, "K7Q4", pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, strings.Repeat(" ", 21)+"╭───────────╮", strings.TrimRight(rows[0], " "))
	assert.Equal(t, strings.Repeat(" ", 21)+"│  K 7 Q 4  │", strings.TrimRight(rows[1], " "))
	assert.Equal(t, pal.Style(theme.Accent, theme.Surface, true), cv.StyleAt(24, 1))
}
