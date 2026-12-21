// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestCellStyle covers the style read by column. Cells that show the same character in different
// styles read apart, and the second cell of a wide character reads as its first.
func TestCellStyle(t *testing.T) {
	t.Parallel()

	pal := Palette(t)
	accent := pal.Style(theme.Accent, theme.Background, true)

	cv := canvas.New(8, 1, pal.Base)
	cv.Text(0, 0, "x", pal.Base, -1)
	cv.Text(2, 0, "x", accent, -1)
	cv.Text(4, 0, "音", accent, -1)

	row, _, _ := strings.Cut(cv.Render(), "\n")

	assert.Equal(t, SGR(pal.Base), CellStyle(t, row, 0))
	assert.Equal(t, SGR(pal.Base), CellStyle(t, row, 1))
	assert.Equal(t, SGR(accent), CellStyle(t, row, 2))
	assert.Equal(t, SGR(accent), CellStyle(t, row, 5), "the wide character's second cell")
	assert.Equal(t, SGR(pal.Base), CellStyle(t, row, 6))
}

// TestCellText covers the character read by column.
//
// A styled row and its plain text read alike, and the second cell of a wide character reads as its
// first.
func TestCellText(t *testing.T) {
	t.Parallel()

	pal := Palette(t)
	accent := pal.Style(theme.Accent, theme.Background, true)

	cv := canvas.New(8, 1, pal.Base)
	cv.Text(0, 0, "x", pal.Base, -1)
	cv.Text(2, 0, "y", accent, -1)
	cv.Text(4, 0, "音", accent, -1)

	styled, _, _ := strings.Cut(cv.Render(), "\n")
	plain, _, _ := strings.Cut(cv.Plain(), "\n")

	for _, row := range []string{styled, plain} {
		assert.Equal(t, "x", CellText(t, row, 0))
		assert.Equal(t, " ", CellText(t, row, 1))
		assert.Equal(t, "y", CellText(t, row, 2))
		assert.Equal(t, "音", CellText(t, row, 4))
		assert.Equal(t, "音", CellText(t, row, 5), "the wide character's second cell")
		assert.Equal(t, " ", CellText(t, row, 6))
	}
}

// TestStyles covers the escape sequences of a style. They are the one a run starts with, the one a
// canvas emits for it, and the one in effect where a text starts on a rendered row.
func TestStyles(t *testing.T) {
	t.Parallel()

	pal := Palette(t)
	accent := pal.Style(theme.Accent, theme.Background, true)

	cv := canvas.New(12, 1, pal.Base)
	cv.Text(0, 0, "plain", pal.Base, -1)
	cv.Text(6, 0, "bold", accent, -1)

	row, _, _ := strings.Cut(cv.Render(), "\n")

	assert.True(t, strings.HasPrefix(SGR(accent), escapeStart), SGR(accent))
	assert.Equal(t, StyleCode(t, accent), StyleAt(t, row, "bold"))
	assert.Equal(t, StyleCode(t, pal.Base), StyleAt(t, row, "plain"))
	assert.NotEqual(t, StyleAt(t, row, "plain"), StyleAt(t, row, "bold"))
}
