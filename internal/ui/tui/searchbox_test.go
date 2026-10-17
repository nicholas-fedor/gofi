// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// boardHeader returns the top row of a design board under testdata/design.
func boardHeader(t *testing.T, board string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "design", board+".txt"))
	require.NoError(t, err)

	return strings.SplitN(string(data), "\n", 2)[0]
}

// header draws the header at 80 columns and returns the canvas.
func header(t *testing.T, crumbs []string, box *searchBox) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(80, 1, pal.Base)

	place := compactBoxPlace(80)
	drawHeader(cv, crumbs, box, &place, pal)

	return cv
}

// TestDrawHeader covers the header's search box at 80 columns. Closed, it shows the full
// placeholder, or the short one when a long breadcrumb pushes the box right, and the breadcrumb
// is cut where it would leave the box narrower than the short placeholder. Open, it shows the
// query with the caret after it and the scope at its right, with a find's kind after it, keeping
// the end of a long query and cutting a long scope name before the kind.
func TestDrawHeader(t *testing.T) {
	t.Parallel()

	closed := searchBox{query: "", scope: "", open: false, typing: false}

	// tests lists each breadcrumb and search box with the header row it draws.
	tests := []struct {
		// name names the case.
		name string
		// want is the header row, as plain text.
		want string
		// crumbs is the breadcrumb after the app name.
		crumbs []string
		// box is what the search box shows.
		box searchBox
	}{
		{
			name: "closed", crumbs: []string{"Albums"}, box: closed,
			want: boardHeader(t, "compact-albums-80x24"),
		},
		{
			name: "pushed right by an artist", crumbs: []string{"Albums", boardArtist}, box: closed,
			want: boardHeader(t, "albums-80x24-artist"),
		},
		{
			name: "long artist", crumbs: []string{"Albums", "The Artist Formerly Known as a Very Long Name"}, box: closed,
			want: "  gofi › Albums › The Artist Formerly Known as…   / Search…             ? help  ",
		},
		{
			name: "open", crumbs: []string{"Search"},
			box:  searchBox{query: "boards", scope: allSources, open: true, typing: true},
			want: boardHeader(t, "search-80x24"),
		},
		{
			name: "long query", crumbs: []string{"Search"},
			box:  searchBox{query: "music has the right to children", scope: "Navidrome", open: true, typing: true},
			want: "  gofi › Search     ▎/ … the right to children▏ Navidrome ▾             ? help  ",
		},
		{
			name: "long scope", crumbs: []string{"Search"},
			box:  searchBox{query: "", scope: "An Extremely Long Server Name", open: true, typing: true},
			want: "  gofi › Search     ▎/ ▏               An Extremely Long… ▾             ? help  ",
		},
		{
			name: "find", crumbs: []string{"Search"},
			box:  searchBox{query: "blue", scope: localName, kind: "albums", open: true, typing: true},
			want: "  gofi › Search     ▎/ blue▏               Local · albums ▾             ? help  ",
		},
		{
			name: "long scope of a find", crumbs: []string{"Search"},
			box:  searchBox{query: "", scope: "An Extremely Long Server Name", kind: "tracks", open: true, typing: true},
			want: "  gofi › Search     ▎/ ▏               An Extre… · tracks ▾             ? help  ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, header(t, tt.crumbs, &tt.box).Plain())
		})
	}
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

			box := searchBox{query: "boards", scope: allSources, open: true, typing: tt.typing}
			row := header(t, []string{searchTitle}, &box).Render()

			assert.Equal(t, designtest.SGR(tt.want), styleOf(t, row, style.GlyphCaret))
		})
	}
}

// TestBoxOf covers the search box showing the search while the Search view shows, and the
// closed box otherwise.
func TestBoxOf(t *testing.T) {
	t.Parallel()

	vw := view{search: boardState(t, 15), searching: false}
	assert.Equal(t, searchBox{query: "", scope: "", open: false, typing: false}, boxOf(&vw))

	vw.searching, vw.typing = true, true
	assert.Equal(t, searchBox{query: "boards", scope: allSources, open: true, typing: true}, boxOf(&vw))
}
