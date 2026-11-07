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

// TestStyles covers the escape sequences of a style: the one a run starts with, the one a canvas
// emits for it, and the one in effect where a text starts on a rendered row.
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
