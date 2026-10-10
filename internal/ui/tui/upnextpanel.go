// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// upNextScroll is how far the wheel has scrolled the Up next panel from where the panel follows
// the current entry. The scroll lasts while the entry that was current when the wheel last
// turned stays current, so the panel follows the queue again once another entry plays.
type upNextScroll struct {
	// anchor is the ID of the entry that was current when the wheel last turned, or 0 when none
	// was.
	anchor uint64
	// shift is how many entries below where it follows the current entry the panel starts, or
	// above it when negative.
	shift int
}

// Up next panel layout, from the 200x50 design board.
const (
	// upNextTitle is the name in the panel's top border.
	upNextTitle = "Up next"
	// upNextHistory is how many played entries the panel keeps above the current one when the
	// queue is longer than the panel.
	upNextHistory = 5
	// upNextMarkerInset is how far the playing marker sits from the inside of the left border.
	upNextMarkerInset = 1
	// upNextTitleInset is how far the titles start from the inside of the left border.
	upNextTitleInset = 3
	// upNextEndInset is how far the lengths end from the inside of the right border.
	upNextEndInset = 1
)

// drawUpNextPanel draws the Up next panel: the whole queue as far as the wheel has scrolled it,
// with the played entries dim, the current one marked in the playing color and the ones after it
// in the body text. The top border counts the entries after the current one and their length. A
// double-click on an entry plays it, and the wheel scrolls the entries.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state whose queue is shown.
//   - scroll: how far the wheel has scrolled the panel.
//   - pal: the styles to draw with.
func drawUpNextPanel(cv *canvas.Canvas, area *rect, st *playback.State, scroll upNextScroll, pal *palette) {
	inside := drawPanel(cv, area, &panelSpec{
		title: upNextTitle, count: queueSummary(upNext(st)), footer: "", toolbar: nil, menus: nil,
		background: theme.Surface, countCells: 0, dashes: 0, focused: false,
	}, pal)

	surface := paletteOn(pal.theme, theme.Surface)
	playing := st.Index()
	first := scroll.first(st, inside.height)

	for i := 0; i < inside.height && first+i < len(st.Queue); i++ {
		index, row := first+i, inside.row+i

		title, length := surface.text, surface.muted

		switch {
		case playing < 0 || index > playing:
			// Entries after the current one keep the body text.
		case index < playing:
			title, length = surface.dim, surface.dim
		default:
			marker := surface.style(theme.Playing, theme.Surface, false)

			title = surface.style(theme.Playing, theme.Surface, true)

			cv.Text(inside.col+upNextMarkerInset, row, glyphPlaying, marker, 1)
		}

		drawUpNextRow(cv, &inside, row, &st.Queue[index].Item, title, length)
		cv.Mark(inside.col, row, inside.width, 1, upNextPanelZone{id: st.Queue[index].ID, rows: inside.height})
	}
}

// drawUpNextRow draws one entry of the Up next panel: its title, cut short before its length,
// and its length at the right, or live for a live entry.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - row: the canvas row.
//   - item: the entry's item.
//   - title: the style of the title.
//   - length: the style of the length.
func drawUpNextRow(cv *canvas.Canvas, inside *rect, row int, item *playback.Item, title, length canvas.Style) {
	text := entryLength(item)
	end := inside.col + inside.width - upNextEndInset
	lengthCol := end - canvas.Width(text)
	titleCol := inside.col + upNextTitleInset

	cv.Text(titleCol, row, canvas.Fit(item.Title, lengthCol-margin-titleCol), title, -1)
	cv.Text(lengthCol, row, text, length, -1)
}

// upNextFirst returns the first entry the Up next panel shows: the top of the queue while it
// fits, or else the entry upNextHistory places above the current one, without leaving rows
// empty at the bottom.
//
// Parameters:
//   - playing: the position of the current entry, or -1.
//   - length: how many entries the queue holds.
//   - rows: how many entries fit.
//
// Returns:
//   - int: the position of the first entry shown.
func upNextFirst(playing, length, rows int) int {
	if length <= rows {
		return 0
	}

	return max(min(playing-upNextHistory, length-rows), 0)
}

// first returns the first entry the Up next panel shows: where it follows the current entry,
// moved by the wheel's shift while the entry it was turned at is current, without leaving rows
// empty at the bottom.
//
// Parameters:
//   - st: the playback state whose queue is shown.
//   - rows: how many entries fit.
//
// Returns:
//   - int: the position of the first entry shown.
func (s *upNextScroll) first(st *playback.State, rows int) int {
	follow := upNextFirst(st.Index(), len(st.Queue), rows)
	if s.anchor != st.Current {
		return follow
	}

	return max(min(follow+s.shift, len(st.Queue)-rows), 0)
}

// scroll moves the Up next panel's entries one row for a step of the wheel, as far as the queue
// reaches, and anchors the scroll to the current entry.
//
// Parameters:
//   - st: the playback state whose queue is shown.
//   - rows: how many entries fit.
//   - key: upKey to show the entry above the first, or downKey to show the one below the last.
func (s *upNextScroll) scroll(st *playback.State, rows int, key string) {
	first := s.first(st, rows)

	switch key {
	case upKey:
		first--
	case downKey:
		first++
	default:
		return
	}

	first = max(min(first, len(st.Queue)-rows), 0)
	s.anchor, s.shift = st.Current, first-upNextFirst(st.Index(), len(st.Queue), rows)
}
