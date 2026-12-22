// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// scopeTag is the tag the tests give the open box for its scope.
type scopeTag struct{}

// Where the compact header at 80 columns places the search box.
const (
	// boxCol is the box's first column.
	boxCol = 20
	// boxEnd is the first column right of the box.
	boxEnd = 60
	// allSources is the scope of a search that asks every source.
	allSources = "all sources"
)

// box draws a search box from col up to column 60 on a row 80 columns wide and returns the
// canvas.
//
// Parameters:
//   - t: the test.
//   - col: the column the box starts at.
//   - b: the box.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func box(t *testing.T, col int, b *Box) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(80, 1, pal.Base)

	b.drawOn(cv, col, boxEnd, pal)

	return cv
}

// cells returns the cells of a row from col up to column 60.
//
// Parameters:
//   - row: the row, with one cell per rune.
//   - col: the first column.
//
// Returns:
//   - string: the cells.
func cells(row string, col int) string {
	return string([]rune(row)[col:boxEnd])
}

// input returns the open box with the input in focus, showing a query, a scope, and a find's kind.
//
// Parameters:
//   - query: the query.
//   - scope: the scope.
//   - kind: the kind of find.
//
// Returns:
//   - Box: the box.
func input(query, scope, kind string) Box {
	return Box{Query: query, Scope: scope, Kind: kind, ScopeTag: scopeTag{}, Open: true, Typing: true}
}

// TestDrawBox covers the search box at 80 columns.
//
// Closed, it shows the full placeholder, or the short one when the box is narrow. Open, it shows
// the query with the caret after it and the scope at its right, with a find's kind after it. It
// keeps the end of a long query and cuts a long scope name before the kind.
func TestDrawBox(t *testing.T) {
	t.Parallel()

	closed := Box{Query: "", Scope: "", Kind: "", ScopeTag: nil, Open: false, Typing: false}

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
			name: "open", box: input("boards", allSources, ""),
			col: boxCol, want: designtest.Frame(t, "search-80x24.txt")[0],
		},
		{
			name: "long query", col: boxCol,
			box:  input("music has the right to children", "Navidrome", ""),
			want: "  gofi › Search     ▎/ … the right to children  Navidrome ▾             ? help  ",
		},
		{
			name: "long scope", col: boxCol,
			box:  input("", "An Extremely Long Server Name", ""),
			want: "  gofi › Search     ▎/                 An Extremely Long… ▾             ? help  ",
		},
		{
			name: "find", col: boxCol,
			box:  input("blue", "Local", "albums"),
			want: "  gofi › Search     ▎/ blue                Local · albums ▾             ? help  ",
		},
		{
			name: "long scope of a find", col: boxCol,
			box:  input("", "An Extremely Long Server Name", "tracks"),
			want: "  gofi › Search     ▎/                 An Extre… · tracks ▾             ? help  ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, cells(tt.want, tt.col), cells(box(t, tt.col, &tt.box).Plain(), tt.col))
		})
	}
}

// TestDrawBoxScopeZone covers the scope of the open box taking clicks under the tag the box is
// handed, and the closed box leaving them to the caller.
func TestDrawBoxScopeZone(t *testing.T) {
	t.Parallel()

	open := input("", "Local", "")
	zone, ok := box(t, boxCol, &open).Zones().At(boxEnd-2, 0)
	require.True(t, ok)
	assert.Equal(t, scopeTag{}, zone.Tag)

	closed := box(t, boxCol, &Box{Query: "", Scope: "", Kind: "", ScopeTag: scopeTag{}, Open: false, Typing: false})
	assert.Empty(t, closed.Zones())
}

// TestSearchBoxCaret covers the caret after the query while the input has focus, and none while the
// results have it.
func TestSearchBoxCaret(t *testing.T) {
	t.Parallel()

	typed := input("boards", allSources, "")
	cv := box(t, boxCol, &typed)

	caret, ok := cv.Caret()
	require.True(t, ok, "the input in focus holds the caret")
	assert.Equal(t, 0, caret.Row)
	assert.Equal(t, "boards ", string([]rune(cv.Plain())[caret.Col-len("boards"):caret.Col+1]),
		"the caret follows the query")

	typed.Typing = false

	_, ok = box(t, boxCol, &typed).Caret()
	assert.False(t, ok, "the box shows no caret while the results have the focus")
}

// TestPlaceholderFor covers the hint of an empty box. The full placeholder shows where it fits, and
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

	assert.Equal(t, 11, Box{}.least())
	assert.Equal(t, shortPlaceholder, placeholderFor(Box{}.least()-padding))
}
