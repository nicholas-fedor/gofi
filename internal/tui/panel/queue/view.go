// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Queue panel copy and toolbar geometry, from the design board.
const (
	// title names the Queue view in its panel's top border, the tab strip, the sidebar and the
	// breadcrumb.
	title = "Queue"
	// helpTitle heads the view's keys in the help overlay.
	helpTitle = "QUEUE"
	// toolbarInset is how far the toolbar ends from the right edge: the corner, five rule cells
	// and a space, as the board places it.
	toolbarInset = 7
	// toolbarDashes is the shortest rule kept between the title and the toolbar.
	toolbarDashes = 2
)

// Draw draws the Queue panel:
//   - the track count and total time in the top border, with the toolbar.
//   - the played and up next counts in the bottom border.
//   - the visible entries, with the cursor row highlighted and the favorites marked.
//
// It changes nothing in state. The cursor and scroll position change only in the update loop,
// and drawing only makes sure the cursor row shows. A click on a row selects it, and a
// double-click plays it. A click on a toolbar button does what its key does.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: the playback state whose queue shows, which entries are favorites, and the zone of
//     the repeat control.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	st := frame.Playback
	count := countText(st.Queue)

	spec := style.Panel{
		Title:      title,
		Count:      count,
		Picked:     caption.Selected(len(s.pickedIDs(st))),
		Footer:     footerText(len(st.Queue), st.Index()),
		Toolbar:    nil,
		Menus:      nil,
		Background: theme.Background,
		CountCells: 0,
		Dashes:     0,
		Focused:    true,
	}
	inside := style.DrawPanel(cv, area, &spec, pal)
	titleEnd := style.TitleEnd(area, &spec)

	toolbar := toolbarSegments(st, pal)
	markToolbar(cv, area.Row, drawToolbar(cv, area, titleEnd, toolbar, pal), toolbar, frame.Control(keymap.Repeat))
	drawList(cv, &inside, st, s, frame.Marks.Queued, pal)
}

// toolbarSegments returns the buttons of the Queue toolbar: shuffle, the repeat mode and clear,
// joined by rule cells.
//
// Parameters:
//   - st: the playback state, whose repeat mode the repeat button names.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the buttons and the rules between them.
func toolbarSegments(st *playback.State, pal *style.Palette) []style.Segment {
	button := pal.Style(theme.Text, theme.SurfaceAlt, false)
	rule := pal.Style(theme.BorderFocus, theme.Background, false)

	return []style.Segment{
		{Style: button, Text: " " + style.GlyphShuffle + " Shuffle "},
		{Style: rule, Text: style.GlyphRule},
		{Style: button, Text: " " + style.GlyphRepeat + " Repeat " + st.Repeat.String() + " "},
		{Style: rule, Text: style.GlyphRule},
		{Style: button, Text: " Clear "},
	}
}

// drawToolbar draws the toolbar into the top border, ending 7 cells from the right edge, with a
// space either side. A panel too narrow for a short rule between the title and the toolbar
// shows no toolbar.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel area.
//   - titleEnd: the first column right of the title, its count and the space after them.
//   - toolbar: the buttons and the rules between them.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the column of the toolbar's first button, or -1 when the toolbar does not show.
func drawToolbar(cv *canvas.Canvas, area *layout.Rect, titleEnd int, toolbar []style.Segment, pal *style.Palette) int {
	start := area.Col + area.Width - toolbarInset - style.MenusWidth(toolbar)
	if start-1-titleEnd < toolbarDashes {
		return -1
	}

	cv.Text(start-1, area.Row, " ", pal.Base, 1)

	col := start
	for _, seg := range toolbar {
		col += cv.Text(col, area.Row, seg.Text, seg.Style, -1)
	}

	cv.Text(col, area.Row, " ", pal.Base, 1)

	return start
}

// drawHeader draws the column titles and the rule below them.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - cols: the columns of the list.
//   - pal: the styles to draw with.
func drawHeader(cv *canvas.Canvas, inside *layout.Rect, cols *columns, pal *style.Palette) {
	row, header := inside.Row, pal.MutedBold

	cv.Text(cols.indexEnd-1, row, "#", header, 1)
	cv.Text(cols.title, row, "Title", header, cols.titleWidth)
	cv.Text(cols.artist, row, "Artist", header, cols.artistWidth)
	cv.Text(cols.album, row, "Album", header, cols.albumWidth)
	cv.Text(cols.lengthEnd-table.LengthWidth, row, table.LengthTitle, header, table.LengthWidth)

	// The rule leaves the last inside cell free, as the design does.
	style.DrawRule(cv, inside.Col, row+1, inside.Width-1, pal.Border)
}

// drawList draws the header and the visible entries below it. The cursor row is highlighted and
// the playing entry marked. The favorites are marked where no playing marker shows. An entry its
// source found cannot play is dim, with unavailable in place of its length. The cursor row marks
// where its title shows, for the Add to playlist menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - st: the playback state whose queue shows.
//   - state: the cursor and scroll position.
//   - favorite: reports whether an entry is a favorite, which marks it where no playing marker
//     shows.
//   - pal: the styles to draw with.
func drawList(
	cv *canvas.Canvas, inside *layout.Rect, st *playback.State, state *State, favorite func(*queue.Item) bool,
	pal *style.Palette,
) {
	entries, playing := st.Queue, st.Index()
	cols := columnsOf(inside, len(entries))
	visible := inside.Height - table.HeaderRows
	cursor := state.cursor.Position(st)
	first := state.cursor.Top(st, visible)

	drawHeader(cv, inside, &cols, pal)

	for at := first; at < first+visible && at < len(entries); at++ {
		row, item := inside.Row+table.HeaderRows+at-first, &entries[at].Item
		length := lengthText(item)

		styles := rowStyles(roleOf(at, playing), pal)
		if state.unavailable(item) {
			styles, length = goneStyles(pal), table.Unavailable
		}

		picked := state.picked.Has(entries[at].ID)
		if picked {
			styles = pickedStyles(at == playing, pal)
		}

		if at == cursor {
			styles = cursorStyles(pal)
			cv.Fill(inside.Col, row, inside.Width-1, 1, styles.other)
			table.MarkCursor(cv, cols.title, row)
		}

		switch {
		case at == playing:
			cv.Text(cols.marker, row, style.GlyphPlaying, styles.marker, 1)
		case picked:
			cv.Text(cols.marker, row, style.GlyphSelected, styles.favorite, 1)
		case favorite(item):
			cv.Text(cols.marker, row, style.GlyphFavorite, styles.favorite, 1)
		default:
			// The marker cell is left blank.
		}

		cols.drawEntry(cv, row, at, item, length, &styles)
		cv.MarkHover(inside.Col, row, inside.Width-1, 1, rowZone{Index: at})
	}

	scrollbar.Draw(cv, &scrollbar.Bar{
		ID: listBar{}, Track: table.Gutter(inside), First: first, Visible: visible, Total: len(entries),
		Focused: !pal.Blurred,
	}, pal)
}
