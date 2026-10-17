// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// searchBox is what the search box in the header shows.
type searchBox struct {
	// query is the search text, while the Search view shows.
	query string
	// scope names the sources the search asks, such as "all sources" or "Navidrome".
	scope string
	// kind names the kind of match a find asks for, such as albums, or is "" for a search of
	// every kind.
	kind string
	// open reports whether the Search view shows, which turns the box into its input: the query,
	// the caret and the scope take the place of the placeholder.
	open bool
	// typing reports whether the input has focus, which lights the caret.
	typing bool
}

// Search box layout, from the design boards.
const (
	// glyphInputEdge marks the left edge of the search box while it is the search input.
	glyphInputEdge = "▎"
	// caretCells is the width of the caret.
	caretCells = 1
	// shortPlaceholder is the hint in a search box too narrow for searchPlaceholder, such as the
	// one a long breadcrumb pushes right.
	shortPlaceholder = "Search…"
	// crumbGap is the space between the breadcrumb and a search box it pushes right.
	crumbGap = 2
	// scopeGap is the space between the caret and the scope, at the least.
	scopeGap = 1
	// scopeEndGap is the space between the scope and the right edge of the box.
	scopeEndGap = 1
)

// boxOf returns what the header's search box shows for the TUI state.
//
// Parameters:
//   - vw: the TUI state.
//
// Returns:
//   - searchBox: the search input while the Search view shows, or else the closed box.
func boxOf(vw *view) searchBox {
	if !vw.searching {
		return searchBox{query: "", scope: "", kind: "", open: false, typing: false}
	}

	return searchBox{
		query: vw.search.query, scope: vw.search.scopeName(), kind: vw.search.kindName(), open: true,
		typing: vw.typing,
	}
}

// drawSearchBox draws the search box on the header row. Closed, it shows the slash and the
// placeholder, cut short when the box is narrow. Open, it shows an edge in the accent color, the
// slash, the query, the caret and, at its right, the scope, a find's kind and a menu arrow, the
// scope cut short where the box is too narrow for them, so the kind shows whole. The end of a long
// query stays next to the caret. The caret takes the accent color while the input has focus. A
// click on the scope searches the next one.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column of the box.
//   - end: the column just right of the box.
//   - box: what the box shows.
//   - pal: the styles to draw with.
func drawSearchBox(cv *canvas.Canvas, col, end int, box *searchBox, pal *style.Palette) {
	cv.Fill(col, 0, end-col, 1, pal.Style(theme.Text, theme.SurfaceAlt, false))
	cv.Text(col+1, 0, "/", pal.Style(theme.Accent, theme.SurfaceAlt, true), 1)

	textCol := col + searchTextCol

	if !box.open {
		hint := pal.Style(theme.TextDim, theme.SurfaceAlt, false)
		cv.Text(textCol, 0, placeholderFor(end-col-searchPadding), hint, -1)

		return
	}

	accent := pal.Style(theme.Accent, theme.SurfaceAlt, false)
	cv.Text(col, 0, glyphInputEdge, accent, 1)

	kind := ""
	if box.kind != "" {
		kind = style.Separator + box.kind
	}

	// The scope, the kind and the arrow take up to half the box, so the query keeps the rest.
	scope := canvas.Fit(box.scope, (end-col)/layout.Halves-canvas.Width(kind+style.MenuArrow)) + kind + style.MenuArrow
	scopeCol := end - scopeEndGap - canvas.Width(scope)
	cv.Text(scopeCol, 0, scope, pal.Style(theme.TextMuted, theme.SurfaceAlt, false), -1)
	cv.Mark(scopeCol, 0, canvas.Width(scope), 1, searchScopeZone{})

	query := canvas.FitTail(box.query, scopeCol-scopeGap-caretCells-textCol)
	caretCol := textCol + cv.Text(textCol, 0, query, pal.Style(theme.Text, theme.SurfaceAlt, false), -1)

	caret := pal.Style(theme.TextDim, theme.SurfaceAlt, false)
	if box.typing {
		caret = accent
	}

	cv.Text(caretCol, 0, style.GlyphCaret, caret, caretCells)
}

// placeholderFor returns the hint of an empty search box.
//
// Parameters:
//   - room: how many cells the hint may take.
//
// Returns:
//   - string: searchPlaceholder when it fits, or else shortPlaceholder, cut to room.
func placeholderFor(room int) string {
	if canvas.Width(searchPlaceholder) <= room {
		return searchPlaceholder
	}

	return canvas.Fit(shortPlaceholder, room)
}
