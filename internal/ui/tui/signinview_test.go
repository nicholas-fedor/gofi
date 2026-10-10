// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// TestSpacedCode covers a code spaced out as the boards show it.
func TestSpacedCode(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "K 7 Q 4", spacedCode("K7Q4"))
	assert.Equal(t, "4 8 2 1 9 3", spacedCode("482193"))
	assert.Empty(t, spacedCode(""))
}

// TestCountdown covers the minutes and seconds left, down to the second, and 0:00 once the time
// is gone.
func TestCountdown(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "14:32", countdown(14*time.Minute+32*time.Second+900*time.Millisecond))
	assert.Equal(t, "0:05", countdown(5*time.Second))
	assert.Equal(t, "0:00", countdown(-time.Second))
}

// TestDrawCodeBox covers a code in its box in the middle of the dialog, as the Link Plex board
// draws it, in the accent on the surface.
func TestDrawCodeBox(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(56, 3, pal.base)
	box := rect{col: 0, row: 0, width: 56, height: 3}

	drawCodeBox(cv, &box, 0, "K7Q4", pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, strings.Repeat(" ", 21)+"╭───────────╮", strings.TrimRight(rows[0], " "))
	assert.Equal(t, strings.Repeat(" ", 21)+"│  K 7 Q 4  │", strings.TrimRight(rows[1], " "))
	assert.Equal(t, pal.style(theme.Accent, theme.Surface, true), cv.StyleAt(24, 1))
}
