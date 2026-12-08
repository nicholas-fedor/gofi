// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package addto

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

// Add to playlist menu layout and copy, from the album detail board.
const (
	// NewPlaylistCopy is the row that creates one of gofi's own playlists, in the Add to playlist
	// menu and in the Playlists view.
	NewPlaylistCopy = "+ New playlist"
	// addToTitle is the menu's title.
	addToTitle = "Add to playlist"
	// addToInset is how far the menu's rows start from its left border: the border and a space,
	// so they start at the title of the row the menu hangs under.
	addToInset = 2
	// addToTitleChrome is how many cells of the top border hold no title: the corners, the dash
	// and the space on either side of it.
	addToTitleChrome = 6
	// addToRowChrome is how many cells of a row are not for the name: the borders and a space on
	// either side of the name.
	addToRowChrome = 4
	// addToChromeRows is how many rows the menu takes beside its entries and its server's heading:
	// the borders and the rule above the rows that create a playlist.
	addToChromeRows = 3
	// headingChrome is how many cells of the server's heading are not its name: a dash and a space
	// on either side of it.
	headingChrome = 4
	// headingLine marks the server's heading among the menu's lines, where an entry's place would be.
	headingLine = -1
)

// Draw draws the open menu under the row under the cursor, with its rows from the row's title.
//
// When the panel has no room under the row, the menu goes over it. The menu lists gofi's own
// playlists, then the row's server's playlists under a rule with the server's name in text-muted,
// then a rule and the rows that create a playlist in text-dim. It hides the cells under it, and
// the cursor's row shows in the selection colors. A click on a row chooses it, and the wheel moves
// the cursor.
//
// Parameters:
//   - cv: the canvas.
//   - panel: the main panel, border included.
//   - pal: the palette.
func (m *Menu) Draw(cv *canvas.Canvas, panel *layout.Rect, pal *style.Palette) {
	anchor, ok := cursorAnchor(cv, panel)
	if !ok {
		return
	}

	listed, made := m.lines()

	shown := min(len(listed), panel.Height-style.BorderCells-addToChromeRows-len(made))
	if shown < 0 {
		return
	}

	content := canvas.Width(addToTitle) + addToTitleChrome - addToRowChrome
	for i := range m.entries {
		content = max(content, canvas.Width(m.entries[i].name))
	}

	if m.server != "" {
		content = max(content, canvas.Width(m.server)+headingChrome-style.BorderCells)
	}

	width := min(content+addToRowChrome, panel.Width-style.BorderCells)
	height := shown + addToChromeRows + len(made)

	box := layout.Rect{
		Col: max(min(anchor.Col-addToInset, panel.Col+panel.Width-1-width), panel.Col+1), Row: anchor.Row + 1,
		Width: width, Height: height,
	}

	if box.Row+box.Height > panel.Row+panel.Height-1 {
		box.Row = max(anchor.Row-box.Height, panel.Row+1)
	}

	edge, fill := pal.Style(theme.BorderFocus, theme.Surface, false), pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, &box, edge, fill)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, menuBoxZone{})

	title := canvas.Fit(addToTitle, max(box.Width-addToTitleChrome, 0))
	cv.Text(box.Col+layout.Margin, box.Row, " "+title+" ", pal.Style(theme.Accent, theme.Surface, true), -1)
	cv.Text(box.Col+layout.Margin, box.Row, " ", fill, 1)
	cv.Text(box.Col+layout.Margin+1+canvas.Width(title), box.Row, " ", fill, 1)

	first := paging.Scrolled(0, cursorLine(listed, m.cursor), shown, len(listed))
	for i := range shown {
		if at := listed[first+i]; at == headingLine {
			m.drawHeading(cv, &box, box.Row+1+i, pal)
		} else {
			drawAddToRow(cv, &box, box.Row+1+i, at, m, pal)
		}
	}

	rule := box.Row + 1 + shown
	cv.Text(box.Col+1, rule, strings.Repeat(style.GlyphRule, box.Width-style.BorderCells),
		pal.Style(theme.Border, theme.Surface, false), -1)

	for i, at := range made {
		drawAddToRow(cv, &box, rule+1+i, at, m, pal)
	}
}

// lines returns the places of the menu's entries in the order its lines show them: the entries
// that add to a playlist, with the server's heading before the first of the server's, and apart
// from them the rows that create a playlist.
//
// Returns:
//   - listed: the places of the entries that add to a playlist, with headingLine where the
//     server's heading shows.
//   - made: the places of the rows that create a playlist.
//
//nolint:nonamedreturns // Same-type returns need names.
func (m *Menu) lines() (listed, made []int) {
	headed := false

	for i := range m.entries {
		switch m.entries[i].kind {
		case addServer:
			if !headed {
				listed, headed = append(listed, headingLine), true
			}

			listed = append(listed, i)
		case newOwn, newServer:
			made = append(made, i)
		default:
			listed = append(listed, i)
		}
	}

	return listed, made
}

// drawHeading draws the rule that heads the row's server's playlists, with the server's name in it.
//
// Parameters:
//   - cv: the canvas.
//   - box: the menu's box.
//   - line: the row it goes on.
//   - pal: the palette.
func (m *Menu) drawHeading(cv *canvas.Canvas, box *layout.Rect, line int, pal *style.Palette) {
	inner := box.Width - style.BorderCells
	rule := pal.Style(theme.Border, theme.Surface, false)
	name := canvas.Fit(m.server, max(inner-headingChrome, 0))

	cv.Text(box.Col+1, line, strings.Repeat(style.GlyphRule, inner), rule, -1)
	cv.Text(box.Col+layout.Margin, line, " "+name+" ", pal.Style(theme.TextMuted, theme.Surface, false), -1)
	cv.Text(box.Col+layout.Margin, line, " ", rule, 1)
	cv.Text(box.Col+layout.Margin+1+canvas.Width(name), line, " ", rule, 1)
}

// drawAddToRow draws one entry of the Add to playlist menu: a playlist's name, or a row that
// creates one in text-dim.
//
// The entry under the cursor is in the selection colors.
//
// Parameters:
//   - cv: the canvas.
//   - box: the menu's box.
//   - line: the row it goes on.
//   - index: the entry's place.
//   - addTo: the menu.
//   - pal: the palette.
func drawAddToRow(cv *canvas.Canvas, box *layout.Rect, line, index int, addTo *Menu, pal *style.Palette) {
	chosen, tone := addTo.entries[index], theme.Text
	if chosen.kind == newOwn || chosen.kind == newServer {
		tone = theme.TextDim
	}

	shown := menu.Row{
		Mark: "", Name: chosen.name, Label: "", MarkStyle: pal.Style(tone, theme.Surface, false),
		NameStyle: pal.Style(tone, theme.Surface, false), LabelStyle: pal.Style(tone, theme.Surface, false),
	}

	if index == addTo.cursor {
		shown.Highlight(pal)
		cv.Fill(box.Col+1, line, box.Width-style.BorderCells, 1, pal.Style(theme.SelectionFg, theme.SelectionBg, false))
	}

	menu.DrawRow(cv, box, line, &shown, addToInset)
	cv.Mark(box.Col+1, line, box.Width-style.BorderCells, 1, menuItemZone{index: index})
}

// cursorLine returns the line of the menu's lines that shows its cursor: the cursor's entry, or the
// last line while the cursor is on a row that creates a playlist.
//
// Parameters:
//   - listed: the places of the entries the lines show, as lines gives them.
//   - cursor: the cursor's place.
//
// Returns:
//   - int: the line, or -1 for no lines.
func cursorLine(listed []int, cursor int) int {
	if at := slices.Index(listed, cursor); at >= 0 {
		return at
	}

	return len(listed) - 1
}

// cursorAnchor returns where the row under the cursor shows its title, as the open view marked it.
//
// When the view marked none, such as the Now playing view, it returns the panel's first row inside
// it.
//
// Parameters:
//   - cv: the canvas, which the open view has drawn and marked.
//   - panel: the main panel, including its border.
//
// Returns:
//   - layout.Rect: the title's cell.
//   - bool: whether the panel has room for a menu.
func cursorAnchor(cv *canvas.Canvas, panel *layout.Rect) (layout.Rect, bool) {
	if panel.Width <= style.BorderCells+addToRowChrome || panel.Height <= style.BorderCells+addToChromeRows+1 {
		return layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}, false
	}

	zones := cv.Zones()
	for _, zone := range slices.Backward(zones) {
		if _, ok := zone.Tag.(table.CursorZone); ok {
			return layout.Rect{Col: zone.Cells.Col, Row: zone.Cells.Row, Width: 1, Height: 1}, true
		}
	}

	return layout.Rect{Col: panel.Col + 1 + addToInset, Row: panel.Row, Width: 1, Height: 1}, true
}
