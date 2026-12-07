// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package upnext

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// panelBar names the scrollbar of the Up next panel in its [scrollbar.Zone].
type panelBar struct{}

// scrollOffset is how far the wheel has scrolled the Up next panel from where the panel follows the
// current entry.
//
// The scroll lasts while the entry that was current when the wheel last turned stays current, so
// the panel follows the queue again once another entry plays.
type scrollOffset struct {
	// anchor is the ID of the entry that was current when the wheel last turned, or 0 when none
	// was.
	anchor uint64
	// shift is how many entries below where it follows the current entry the panel starts, or
	// above it when negative.
	shift int
}

// Look is how the Up next panel shows beyond its queue.
//
// It holds how far the wheel has scrolled the panel, and its cursor while it has focus.
type Look struct {
	// scroll is how far the wheel has scrolled the panel.
	scroll scrollOffset
	// Cursor is the position of the entry under the cursor while the panel has focus, or -1.
	Cursor int
}

// Up next panel layout, from the 200x50 design board.
const (
	// panelTitle is the name in the panel's top border.
	panelTitle = "Up next"
	// panelHistory is how many played entries the panel keeps above the current one when the
	// queue is longer than the panel.
	panelHistory = 5
	// upNextMarkerInset is how far the playing marker sits from the inside of the left border.
	upNextMarkerInset = 1
	// upNextTitleInset is how far the titles start from the inside of the left border.
	upNextTitleInset = 3
	// upNextEndInset is how far the lengths end from the inside of the right border.
	upNextEndInset = 1
)

// DrawPanel draws the Up next panel, the whole queue as far as the wheel has scrolled it.
//
// The played entries are dim. The current one is marked in the playing color, and the ones after
// it are in the body text. The top border counts the entries after the current one and their
// length. While the panel has focus, its border takes the focus colors and the entry under its
// cursor the selection colors. Each entry takes its [PanelZone], so a double-click on an entry
// plays it and the wheel scrolls the entries.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state whose queue is shown.
//   - look: how far the wheel has scrolled the panel, and its cursor.
//   - pal: the styles to draw with.
func DrawPanel(
	cv *canvas.Canvas, area *layout.Rect, st *playback.State, look *Look, pal *style.Palette,
) {
	inside := style.DrawPanel(cv, area, &style.Panel{
		Title: panelTitle, Count: summary(st.UpNext()), Picked: "", Footer: "", Toolbar: nil, Menus: nil,
		Background: theme.Surface, CountCells: 0, Dashes: 0, Focused: look.Cursor >= 0,
	}, pal)

	surface := style.On(pal.Theme, theme.Surface)
	playing := st.Index()
	first := look.scroll.first(st, inside.Height)

	for i := 0; i < inside.Height && first+i < len(st.Queue); i++ {
		index, row := first+i, inside.Row+i

		title, length := surface.Text, surface.Muted

		switch {
		case playing < 0 || index > playing:
			// Entries after the current one keep the body text.
		case index < playing:
			title, length = surface.Dim, surface.Dim
		default:
			marker := surface.Style(theme.Playing, theme.Surface, false)

			title = surface.Style(theme.Playing, theme.Surface, true)

			cv.Text(inside.Col+upNextMarkerInset, row, style.GlyphPlaying, marker, 1)
		}

		if index == look.Cursor {
			title, length = surface.CursorBold, surface.Cursor

			// The cursor stops short of the last column, which holds the scrollbar.
			cv.Fill(inside.Col, row, inside.Width-1, 1, surface.Cursor)

			if index == playing {
				cv.Text(inside.Col+upNextMarkerInset, row, style.GlyphPlaying, surface.Cursor, 1)
			}
		}

		drawRow(cv, &inside, row, &st.Queue[index].Item, title, length)
		cv.Mark(inside.Col, row, inside.Width-1, 1, PanelZone{ID: st.Queue[index].ID, Rows: inside.Height})
	}

	track := layout.Rect{Col: inside.Col + inside.Width - 1, Row: inside.Row, Width: 1, Height: inside.Height}

	scrollbar.Draw(cv, &scrollbar.Bar{
		ID: panelBar{}, Track: track, First: first, Visible: inside.Height, Total: len(st.Queue),
		Focused: look.Cursor >= 0,
	}, pal)
}

// drawRow draws one entry of the Up next panel.
//
// Its title is cut short before its length. Its length shows at the right, or live for a live
// entry.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - row: the canvas row.
//   - item: the entry's item.
//   - title: the style of the title.
//   - length: the style of the length.
func drawRow(cv *canvas.Canvas, inside *layout.Rect, row int, item *queue.Item, title, length canvas.Style) {
	text := caption.EntryLength(item)
	end := inside.Col + inside.Width - upNextEndInset
	lengthCol := end - canvas.Width(text)
	titleCol := inside.Col + upNextTitleInset

	cv.Text(titleCol, row, canvas.Fit(item.Title, lengthCol-layout.Margin-titleCol), title, -1)
	cv.Text(lengthCol, row, text, length, -1)
}

// firstRow returns the first entry the Up next panel shows.
//
// While the queue fits, it is the top of the queue. Otherwise it is the entry 5 places above the
// current one, without leaving rows empty at the bottom.
//
// Parameters:
//   - playing: the position of the current entry, or -1.
//   - length: how many entries the queue holds.
//   - rows: how many entries fit.
//
// Returns:
//   - int: the position of the first entry shown.
func firstRow(playing, length, rows int) int {
	if length <= rows {
		return 0
	}

	return max(min(playing-panelHistory, length-rows), 0)
}

// first returns the first entry the Up next panel shows.
//
// It is where the panel follows the current entry. While the entry the wheel was turned at stays
// current, the wheel's shift moves it. It never leaves rows empty at the bottom.
//
// Parameters:
//   - st: the playback state whose queue is shown.
//   - rows: how many entries fit.
//
// Returns:
//   - int: the position of the first entry shown.
func (s *scrollOffset) first(st *playback.State, rows int) int {
	follow := firstRow(st.Index(), len(st.Queue), rows)
	if s.anchor != st.Current {
		return follow
	}

	return max(min(follow+s.shift, len(st.Queue)-rows), 0)
}

// hold keeps the panel starting at an entry while the entry current now stays current.
//
// The entry goes no further than the queue reaches.
//
// Parameters:
//   - st: the playback state whose queue is shown.
//   - rows: how many entries fit.
//   - first: the position of the first entry to show.
func (s *scrollOffset) hold(st *playback.State, rows, first int) {
	first = max(min(first, len(st.Queue)-rows), 0)
	s.anchor, s.shift = st.Current, first-firstRow(st.Index(), len(st.Queue), rows)
}

// reveal scrolls the Up next panel as little as it takes to show the entry at a position, such
// as the one under the panel's cursor.
//
// It anchors the scroll to the current entry.
//
// Parameters:
//   - st: the playback state whose queue is shown.
//   - rows: how many entries fit.
//   - at: the position of the entry to show.
func (s *scrollOffset) reveal(st *playback.State, rows, at int) {
	first := s.first(st, rows)
	if shown := paging.Scrolled(first, at, rows, len(st.Queue)); shown != first {
		s.hold(st, rows, shown)
	}
}

// step scrolls the Up next panel's entries 3 rows for a step of the wheel.
//
// The entries go as far as the queue reaches. It anchors the scroll to the current entry.
//
// Parameters:
//   - st: the playback state whose queue is shown.
//   - rows: how many entries fit.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
func (s *scrollOffset) step(st *playback.State, rows int, key string) {
	s.hold(st, rows, s.first(st, rows)+paging.WheelStep(key))
}
