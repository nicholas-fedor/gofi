// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Where the compact header at 80 columns places the search box.
const (
	// boxCol is the box's first column.
	boxCol = 20
	// boxEnd is the column just right of the box.
	boxEnd = 60
)

// box draws a search box from col up to column 60 on a row 80 columns wide and returns the
// canvas.
func box(t *testing.T, col int, b *Box) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(80, 1, pal.Base)

	b.Draw(cv, col, boxEnd, pal)

	return cv
}

// cells returns the cells of a row from col up to column 60.
func cells(row string, col int) string {
	return string([]rune(row)[col:boxEnd])
}

// TestDrawBox covers the search box at 80 columns. Closed, it shows the full placeholder, or the
// short one when the box is narrow. Open, it shows the query with the caret after it and the
// scope at its right, with a find's kind after it. It keeps the end of a long query and cuts a
// long scope name before the kind.
func TestDrawBox(t *testing.T) {
	t.Parallel()

	closed := Box{query: "", scope: "", kind: "", open: false, typing: false}

	// tests lists each search box with where it starts and the header row that shows it.
	tests := []struct {
		// name names the case.
		name string
		// want is the header row that shows the box, as plain text.
		want string
		// box is what the search box shows.
		box Box
		// col is the box's first column.
		col int
	}{
		{name: "closed", box: closed, col: boxCol, want: designtest.Frame(t, "compact-albums-80x24.txt")[0]},
		{
			name: "narrow", box: closed, col: 49,
			want: "  gofi › Albums › The Artist Formerly Known as…   / Search…             ? help  ",
		},
		{
			name: "open", box: Box{query: "boards", scope: allSourcesName, kind: "", open: true, typing: true},
			col: boxCol, want: designtest.Frame(t, "search-80x24.txt")[0],
		},
		{
			name: "long query", col: boxCol,
			box:  Box{query: "music has the right to children", scope: "Navidrome", kind: "", open: true, typing: true},
			want: "  gofi › Search     ▎/ … the right to children▏ Navidrome ▾             ? help  ",
		},
		{
			name: "long scope", col: boxCol,
			box:  Box{query: "", scope: "An Extremely Long Server Name", kind: "", open: true, typing: true},
			want: "  gofi › Search     ▎/ ▏               An Extremely Long… ▾             ? help  ",
		},
		{
			name: "find", col: boxCol,
			box:  Box{query: "blue", scope: "Local", kind: "albums", open: true, typing: true},
			want: "  gofi › Search     ▎/ blue▏               Local · albums ▾             ? help  ",
		},
		{
			name: "long scope of a find", col: boxCol,
			box:  Box{query: "", scope: "An Extremely Long Server Name", kind: "tracks", open: true, typing: true},
			want: "  gofi › Search     ▎/ ▏               An Extre… · tracks ▾             ? help  ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, cells(tt.want, tt.col), cells(box(t, tt.col, &tt.box).Plain(), tt.col))
		})
	}
}

// TestDrawBoxScopeZone covers the scope of the open box taking clicks, and the closed box leaving
// them to the caller.
func TestDrawBoxScopeZone(t *testing.T) {
	t.Parallel()

	open := box(t, boxCol, &Box{query: "", scope: "Local", kind: "", open: true, typing: true})
	zone, ok := open.Zones().At(boxEnd-2, 0)
	require.True(t, ok)
	assert.Equal(t, ScopeZone{}, zone.Tag)

	closed := box(t, boxCol, &Box{query: "", scope: "", kind: "", open: false, typing: false})
	assert.Empty(t, closed.Zones())
}

// TestSearchBoxCaret covers the caret taking the accent color while the input has focus, and
// the dim color while the results have it.
func TestSearchBoxCaret(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

	// tests lists each focus with the style the caret takes.
	tests := []struct {
		// name names the case.
		name string
		// want is the caret's style.
		want canvas.Style
		// typing is whether the input has focus.
		typing bool
	}{
		{name: "input", want: pal.Style(theme.Accent, theme.SurfaceAlt, false), typing: true},
		{name: "results", want: pal.Style(theme.TextDim, theme.SurfaceAlt, false), typing: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := Box{query: "boards", scope: allSourcesName, kind: "", open: true, typing: tt.typing}
			row := box(t, boxCol, &b).Render()

			assert.Equal(t, designtest.SGR(tt.want), styleOf(t, row, style.GlyphCaret))
		})
	}
}

// TestPlaceholderFor covers the hint of an empty box: the full placeholder where it fits, and
// the short one, cut to the room, where it does not.
func TestPlaceholderFor(t *testing.T) {
	t.Parallel()

	assert.Equal(t, placeholder, placeholderFor(40))
	assert.Equal(t, shortPlaceholder, placeholderFor(10))
	assert.Equal(t, "Sea…", placeholderFor(4))
}

// TestLeast covers the narrowest box, which still holds the slash and the short placeholder.
func TestLeast(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 11, Box{}.Least())
	assert.Equal(t, shortPlaceholder, placeholderFor(Box{}.Least()-padding))
}
