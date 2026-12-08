// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDrawThemeRow covers a cursor row filling the section's width in the selection colors. The
// theme's swatches are on its own colors, and the gaps between them are on the row's colors. The
// test also covers the Terminal theme's row, whose swatches sample the terminal's palette.
func TestDrawThemeRow(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	rig := newBoardRig(t)
	mocha := rig.state.choices[3]
	look := themeCursorLook(focusThemes, pal)

	got := canvas.New(75, 1, pal.Base)
	drawThemeRow(got, &layout.Rect{Col: 1, Row: 0, Width: 73, Height: 1}, &mocha, &look)

	want := canvas.New(75, 1, pal.Base)
	want.Fill(1, 0, 73, 1, pal.Cursor)
	want.Text(4, 0, "Catppuccin Mocha", pal.CursorBold, -1)
	want.Text(25, 0, "dark", pal.Cursor, -1)

	for i, tok := range []theme.Token{theme.Background, theme.Surface, theme.Accent, theme.AccentAlt, theme.Text} {
		want.Fill(59+3*i, 0, 2, 1, canvas.Style{FG: nil, BG: mocha.theme.Color(tok)})
	}

	assert.Equal(t, want.Render(), got.Render())

	terminal := rig.state.choices[2]
	plain := themePlainLook(pal)
	row := canvas.New(75, 1, pal.Base)
	drawThemeRow(row, &layout.Rect{Col: 1, Row: 0, Width: 73, Height: 1}, &terminal, &plain)

	want = canvas.New(75, 1, pal.Base)
	want.Text(4, 0, "Terminal (ANSI)", pal.Text, -1)
	want.Text(25, 0, "auto", pal.Dim, -1)

	// Because the Terminal theme's own background and text are the terminal's defaults, its
	// swatches sample the terminal's palette, as the board shows.
	for i, sample := range []color.Color{ansi.Black, ansi.Red, ansi.Green, ansi.Blue, ansi.White} {
		want.Fill(59+3*i, 0, 2, 1, canvas.Style{FG: nil, BG: sample})
	}

	assert.Equal(t, want.Render(), row.Render(), "the Terminal row")
}
