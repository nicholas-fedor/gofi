// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// MenuZones holds the tags of the zones the caller owns that the Add to playlist menu marks, which
// it shares with the other menus that hang over the panels.
type MenuZones struct {
	// Box is the tag of the menu's box.
	Box any
	// Item returns the tag of the menu's row at an index.
	Item func(index int) any
}

// Add to playlist menu layout and copy, from the album detail board.
const (
	// addToTitle is the menu's title.
	addToTitle = "Add to playlist"
	// addToInset is how far the menu's rows start from its left border: the border and a space,
	// so they start at the title of the row the menu hangs under.
	addToInset = 2
	// addToTitleChrome is how many cells of the top border hold no title: the corners, the dash
	// and the space on either side of it.
	addToTitleChrome = 6
	// addToRowChrome is how many cells of a row hold no name: the borders and a space on either
	// side of it.
	addToRowChrome = 4
	// addToFixedRows is how many rows the menu takes beside its playlists: the borders, the rule
	// and the row that creates a playlist.
	addToFixedRows = 4
)

// DrawAddTo draws the open Add to playlist menu under the row under the cursor, with its rows
// from the row's title. When the panel holds no room under the row, the menu goes over it. The
// menu holds the playlists, a rule, and the row that creates a playlist in text-dim. It hides the
// cells under it, and the cursor's row shows in the selection colors. A click on a row chooses
// it, and the wheel moves the cursor.
//
// Parameters:
//   - cv: the canvas to draw on, which the open view has drawn and marked.
//   - panel: the main panel, including its border.
//   - addTo: the menu.
//   - zones: the tags of the menu's box and rows.
//   - pal: the styles to draw with.
func DrawAddTo(cv *canvas.Canvas, panel *layout.Rect, addTo *AddTo, zones *MenuZones, pal *style.Palette) {
	anchor, ok := cursorAnchor(cv, panel)
	if !ok {
		return
	}

	shown := min(len(addTo.names), panel.Height-style.BorderCells-addToFixedRows)
	if shown < 0 {
		return
	}

	content := canvas.Width(addToTitle) + addToTitleChrome - addToRowChrome
	for _, name := range append([]string{NewPlaylistCopy}, addTo.names...) {
		content = max(content, canvas.Width(name))
	}

	width := min(content+addToRowChrome, panel.Width-style.BorderCells)
	height := shown + addToFixedRows

	box := layout.Rect{
		Col: max(min(anchor.Col-addToInset, panel.Col+panel.Width-1-width), panel.Col+1), Row: anchor.Row + 1,
		Width: width, Height: height,
	}

	if box.Row+box.Height > panel.Row+panel.Height-1 {
		box.Row = max(anchor.Row-box.Height, panel.Row+1)
	}

	edge, fill := pal.Style(theme.BorderFocus, theme.Surface, false), pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, &box, edge, fill)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, zones.Box)

	title := canvas.Fit(addToTitle, max(box.Width-addToTitleChrome, 0))
	cv.Text(box.Col+layout.Margin, box.Row, " "+title+" ", pal.Style(theme.Accent, theme.Surface, true), -1)
	cv.Text(box.Col+layout.Margin, box.Row, " ", fill, 1)
	cv.Text(box.Col+layout.Margin+1+canvas.Width(title), box.Row, " ", fill, 1)

	first := paging.Scrolled(0, min(addTo.cursor, len(addTo.names)-1), shown, len(addTo.names))
	for i := range shown {
		drawAddToRow(cv, &box, box.Row+1+i, first+i, addTo, zones, pal)
	}

	rule := box.Row + 1 + shown
	cv.Text(box.Col+1, rule, strings.Repeat(style.GlyphRule, box.Width-style.BorderCells),
		pal.Style(theme.Border, theme.Surface, false), -1)
	drawAddToRow(cv, &box, rule+1, len(addTo.names), addTo, zones, pal)
}

// drawAddToRow draws one row of the Add to playlist menu: a playlist's name, or the row that
// creates one in text-dim. The row under the cursor is in the selection colors.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the menu, including its border.
//   - line: the row's canvas row.
//   - index: the row's place among the playlists, len(addTo.names) for the row that creates one.
//   - addTo: the menu.
//   - zones: the tags of the menu's rows.
//   - pal: the styles to draw with.
func drawAddToRow(
	cv *canvas.Canvas, box *layout.Rect, line, index int, addTo *AddTo, zones *MenuZones, pal *style.Palette,
) {
	name, tone := NewPlaylistCopy, theme.TextDim
	if index < len(addTo.names) {
		name, tone = addTo.names[index], theme.Text
	}

	shown := menu.Row{
		Mark: "", Name: name, Label: "", MarkStyle: pal.Style(tone, theme.Surface, false),
		NameStyle: pal.Style(tone, theme.Surface, false), LabelStyle: pal.Style(tone, theme.Surface, false),
	}

	if index == addTo.cursor {
		shown.Highlight(pal)
		cv.Fill(box.Col+1, line, box.Width-style.BorderCells, 1, pal.Style(theme.SelectionFg, theme.SelectionBg, false))
	}

	menu.DrawRow(cv, box, line, &shown, addToInset)
	cv.Mark(box.Col+1, line, box.Width-style.BorderCells, 1, zones.Item(index))
}

// cursorAnchor returns where the row under the cursor shows its title, as the open view marked
// it. When the view marked none, such as the Now playing view, it returns the panel's first row
// inside it.
//
// Parameters:
//   - cv: the canvas the view drew on.
//   - panel: the main panel, including its border.
//
// Returns:
//   - layout.Rect: the title's cell.
//   - bool: whether the panel holds room for a menu.
func cursorAnchor(cv *canvas.Canvas, panel *layout.Rect) (layout.Rect, bool) {
	if panel.Width <= style.BorderCells+addToRowChrome || panel.Height <= style.BorderCells+addToFixedRows {
		return layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}, false
	}

	zones := cv.Zones()
	for _, zone := range slices.Backward(zones) {
		if _, ok := zone.Tag.(table.CursorZone); ok {
			return layout.Rect{Col: zone.Col, Row: zone.Row, Width: 1, Height: 1}, true
		}
	}

	return layout.Rect{Col: panel.Col + 1 + addToInset, Row: panel.Row, Width: 1, Height: 1}, true
}
