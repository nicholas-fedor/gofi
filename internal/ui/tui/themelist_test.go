// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// TestDrawThemeRow covers a cursor row filling the section's width in the selection colors,
// with the theme's swatches on its own colors and the gaps between them on the row's colors,
// and the Terminal theme's row, whose swatches sample the terminal's palette.
func TestDrawThemeRow(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rig := newBoardRig(t)
	mocha := rig.state.choices[3]
	look := themeCursorLook(focusThemes, pal)

	got := canvas.New(75, 1, pal.base)
	drawThemeRow(got, &rect{col: 1, row: 0, width: 73, height: 1}, &mocha, &look)

	want := canvas.New(75, 1, pal.base)
	want.Fill(1, 0, 73, 1, pal.cursor)
	want.Text(4, 0, "Catppuccin Mocha", pal.cursorBold, -1)
	want.Text(25, 0, "dark", pal.cursor, -1)

	for i, tok := range []theme.Token{theme.Background, theme.Surface, theme.Accent, theme.AccentAlt, theme.Text} {
		want.Fill(59+3*i, 0, 2, 1, canvas.Style{FG: nil, BG: mocha.theme.Color(tok)})
	}

	assert.Equal(t, want.Render(), got.Render())

	terminal := rig.state.choices[2]
	plain := themePlainLook(pal)
	row := canvas.New(75, 1, pal.base)
	drawThemeRow(row, &rect{col: 1, row: 0, width: 73, height: 1}, &terminal, &plain)

	want = canvas.New(75, 1, pal.base)
	want.Text(4, 0, "Terminal (ANSI)", pal.text, -1)
	want.Text(25, 0, "auto", pal.dim, -1)

	// The Terminal theme's own background and text are the terminal's defaults, so its swatches
	// sample the terminal's palette, as the board shows.
	for i, sample := range []color.Color{ansi.Black, ansi.Red, ansi.Green, ansi.Blue, ansi.White} {
		want.Fill(59+3*i, 0, 2, 1, canvas.Style{FG: nil, BG: sample})
	}

	assert.Equal(t, want.Render(), row.Render(), "the Terminal row")
}
