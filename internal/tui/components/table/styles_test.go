// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestStylesCell covers the primary style of the first column, the secondary style up to the
// table's others, and the other style from there on.
func TestStylesCell(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	styles := PlainStyles(&Row{Cells: nil, Note: nil, Playing: true, Pending: false, Favorite: false, Failed: false, Selected: false}, pal)

	assert.Equal(t, pal.Style(theme.Playing, theme.Background, true), styles.cell(0, 2), "a playing row is bright")
	assert.Equal(t, pal.Style(theme.Text, theme.Background, false), styles.cell(1, 2))
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false), styles.cell(2, 2))
}

// TestCursorStyles covers the row under the cursor taking the selection colors throughout, with its
// first column in bold.
func TestCursorStyles(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	styles := CursorStyles(pal)
	selected := pal.Style(theme.SelectionFg, theme.SelectionBg, false)

	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), styles.Primary)
	assert.Equal(t, Styles{
		Primary: styles.Primary, Secondary: selected, Other: selected, Tag: selected, Marker: selected,
		Favorite: selected, Failed: selected, Selected: selected, Scrolls: true,
	}, styles)
}

// TestPlainStyles covers rows away from the cursor, of which a playing row brightens its title and
// a row still loading dims it. A row the user picked draws every column and its mark in the accent,
// with its title in bold while it plays.
func TestPlainStyles(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	accent := pal.Style(theme.Accent, theme.Background, false)

	tests := []struct {
		// name names the case.
		name string
		// row is what the table draws.
		row Row
		// primary, secondary, and other are the column styles it takes.
		primary, secondary, other canvas.Style
	}{
		{
			name: "plain",
			row: Row{
				Cells: nil, Note: nil, Playing: false, Pending: false, Favorite: false, Failed: false, Selected: false,
			},
			primary: pal.Style(theme.Text, theme.Background, false), secondary: pal.Style(theme.Text, theme.Background, false),
			other: pal.Style(theme.TextMuted, theme.Background, false),
		},
		{
			name: "playing",
			row: Row{
				Cells: nil, Note: nil, Playing: true, Pending: false, Favorite: false, Failed: false, Selected: false,
			},
			primary: pal.Style(theme.Playing, theme.Background, true), secondary: pal.Style(theme.Text, theme.Background, false),
			other: pal.Style(theme.TextMuted, theme.Background, false),
		},
		{
			name: "pending",
			row: Row{
				Cells: nil, Note: nil, Playing: false, Pending: true, Favorite: false, Failed: false, Selected: false,
			},
			primary: pal.Style(theme.TextDim, theme.Background, false), secondary: pal.Style(theme.Text, theme.Background, false),
			other: pal.Style(theme.TextMuted, theme.Background, false),
		},
		{
			name: "selected",
			row: Row{
				Cells: nil, Note: nil, Playing: false, Pending: false, Favorite: false, Failed: false, Selected: true,
			},
			primary: accent, secondary: accent, other: accent,
		},
		{
			name: "selected and playing",
			row: Row{
				Cells: nil, Note: nil, Playing: true, Pending: false, Favorite: false, Failed: false, Selected: true,
			},
			primary: pal.Style(theme.Accent, theme.Background, true), secondary: accent, other: accent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			styles := PlainStyles(&tt.row, pal)
			assert.Equal(t, tt.primary, styles.Primary)
			assert.Equal(t, tt.secondary, styles.Secondary)
			assert.Equal(t, tt.other, styles.Other)
			assert.Equal(t, accent, styles.Selected)
		})
	}
}

// TestFailedStyles covers a row whose item would not play, with every column dim and the failed
// mark in error.
func TestFailedStyles(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	dim := pal.Style(theme.TextDim, theme.Background, false)

	assert.Equal(t, Styles{
		Primary: dim, Secondary: dim, Other: dim, Tag: dim, Marker: dim, Favorite: dim,
		Failed: pal.Style(theme.Error, theme.Background, false), Selected: dim,
	}, FailedStyles(pal))
}
