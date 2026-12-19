// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Box is what the search box in the header shows.
type Box struct {
	// ScopeTag is the tag the open box marks its scope with, whose clicks the Search view takes.
	ScopeTag any
	// Query is the search text, while the Search view shows.
	Query string
	// Scope names the sources the search asks, such as "all sources" or "Navidrome".
	Scope string
	// Kind names the kind of match a find requests, such as albums, or is "" for a search of
	// every kind.
	Kind string
	// Open reports whether the Search view shows, which turns the box into its input. The query,
	// the caret and the scope then take the place of the placeholder.
	Open bool
	// Typing reports whether the input has focus, which lights the caret.
	Typing bool
}

// Search box layout, from the design boards.
const (
	// glyphInputEdge marks the left edge of the search box while it is the search input.
	glyphInputEdge = "▎"
	// shortPlaceholder is the hint in a search box too narrow for the full hint,
	// "Search artists, albums, tracks…", such as the box a long breadcrumb pushes right.
	shortPlaceholder = "Search…"
	// placeholder is the hint in the empty search box.
	placeholder = "Search artists, albums, tracks…"
	// padding is the search box width not available to the placeholder.
	padding = 4
	// textCol is where the placeholder starts within the search box, after the slash.
	textCol = 3
	// scopeGap is the space between the caret and the scope, at the least.
	scopeGap = 1
	// scopeEndGap is the space between the scope and the right edge of the box.
	scopeEndGap = 1
)

// drawOn draws the search box on the header row.
//
// Closed, it shows the slash and the placeholder, cut short when the box is narrow. Open, it
// shows an edge in the accent color, the slash, the query and the caret. At its right it shows
// the scope, a find's kind and a menu arrow. The scope alone is cut short where the box is too
// narrow for them, and the kind shows whole. A long query shows its end, next to the caret. The
// caret takes the accent color while the input has focus. The scope takes clicks under the box's
// ScopeTag.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column of the box.
//   - end: the first column right of the box.
//   - pal: the styles to draw with.
func (b Box) drawOn(cv *canvas.Canvas, col, end int, pal *style.Palette) {
	cv.Fill(col, 0, end-col, 1, pal.Style(theme.Text, theme.SurfaceAlt, false))
	cv.Text(col+1, 0, "/", pal.Style(theme.Accent, theme.SurfaceAlt, true), 1)

	start := col + textCol

	if !b.Open {
		hint := pal.Style(theme.TextDim, theme.SurfaceAlt, false)
		cv.Text(start, 0, placeholderFor(end-col-padding), hint, -1)

		return
	}

	accent := pal.Style(theme.Accent, theme.SurfaceAlt, false)
	cv.Text(col, 0, glyphInputEdge, accent, 1)

	kind := ""
	if b.Kind != "" {
		kind = style.Separator + b.Kind
	}

	// The scope, the kind and the arrow take up to half the box. The rest is left for the query.
	scope := canvas.Fit(b.Scope, (end-col)/layout.Halves-canvas.Width(kind+style.MenuArrow)) + kind + style.MenuArrow
	scopeCol := end - scopeEndGap - canvas.Width(scope)
	cv.Text(scopeCol, 0, scope, pal.Style(theme.TextMuted, theme.SurfaceAlt, false), -1)
	cv.MarkHover(scopeCol, 0, canvas.Width(scope), 1, b.ScopeTag)

	query := canvas.FitTail(b.Query, scopeCol-scopeGap-style.CaretCells-start)
	caretCol := start + cv.Text(start, 0, query, pal.Style(theme.Text, theme.SurfaceAlt, false), -1)

	caret := pal.Style(theme.TextDim, theme.SurfaceAlt, false)
	if b.Typing {
		caret = accent
	}

	cv.Text(caretCol, 0, style.GlyphCaret, caret, style.CaretCells)
}

// least returns the narrowest the box may be, which still shows its short placeholder, Search….
//
// Returns:
//   - int: the width, in cells.
func (Box) least() int {
	return padding + canvas.Width(shortPlaceholder)
}

// placeholderFor returns the hint of an empty search box.
//
// Parameters:
//   - room: how many cells the hint may take.
//
// Returns:
//   - string: "Search artists, albums, tracks…" when it fits, or else shortPlaceholder, cut to
//     room.
func placeholderFor(room int) string {
	if canvas.Width(placeholder) <= room {
		return placeholder
	}

	return canvas.Fit(shortPlaceholder, room)
}
