// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
)

// TestStylesCell covers the primary style of the first column, the secondary style up to the
// table's others, and the other style from there on.
func TestStylesCell(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	styles := PlainStyles(&Row{Cells: nil, Note: nil, Playing: true, Pending: false, Favorite: false, Failed: false}, pal)

	assert.Equal(t, pal.Style(theme.Playing, theme.Background, true), styles.Cell(0, 2), "a playing row is bright")
	assert.Equal(t, pal.Style(theme.Text, theme.Background, false), styles.Cell(1, 2))
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false), styles.Cell(2, 2))
}

// TestCursorStyles covers the row under the cursor taking the selection colors throughout, its
// first column in bold.
func TestCursorStyles(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	styles := CursorStyles(pal)
	selected := pal.Style(theme.SelectionFg, theme.SelectionBg, false)

	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), styles.Primary)
	assert.Equal(t, Styles{
		Primary: styles.Primary, Secondary: selected, Other: selected, Marker: selected, Favorite: selected,
		Failed: selected,
	}, styles)
}

// TestFailedStyles covers a row whose item would not play: every column dim, and the failed mark
// in error.
func TestFailedStyles(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	dim := pal.Style(theme.TextDim, theme.Background, false)

	assert.Equal(t, Styles{
		Primary: dim, Secondary: dim, Other: dim, Marker: dim, Favorite: dim,
		Failed: pal.Style(theme.Error, theme.Background, false),
	}, FailedStyles(pal))
}
