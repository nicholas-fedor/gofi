// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Now playing panel geometry, from the full layout boards and the player bar states.
const (
	// artCol is the first column of the cover art.
	artCol = 2
	// artWidth is the width of the cover art in cells.
	artWidth = 8
	// artRows is the height of the cover art: the info block and the progress row.
	artRows = blockRows + 1
	// nowPlayingInfoCol is the first column of the info block and the progress row, past the art.
	nowPlayingInfoCol = 12
	// nowPlayingEndInset is how far the next track and the progress row end from the right edge
	// of the window: the border and two blank cells.
	nowPlayingEndInset = 3
	// sourceMarkGap is the space between the source's status mark and its name.
	sourceMarkGap = 1
)

// drawNowPlaying draws the Now playing panel of the full layout from row down: the cover art,
// the info block, the controls with the volume, the next track mirrored on the right with the
// current track's source below it, and the progress row across the info area. The panel's top
// border is the divider, labeled Now playing on the left and Next on the right.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the top border's row.
//   - st: the playback state to show.
//   - vw: the TUI state, which holds the sources and their status.
//   - pal: the styles to draw with.
func drawNowPlaying(cv *canvas.Canvas, row int, st *playback.State, vw *view, pal *palette) {
	width := cv.Width()
	surface := paletteOn(pal.theme, theme.Surface)

	drawRoundBox(cv, &rect{col: 0, row: row, width: width, height: nowPlayingRows}, surface.border, surface.base)
	cv.Text(margin, row, nowPlayingLabel, surface.mutedBold, -1)
	drawArt(cv, row+1, st, pal)

	end := width - nowPlayingEndInset
	area := rect{col: nowPlayingInfoCol, row: row + 1, width: end - nowPlayingInfoCol, height: artRows}
	tr := transport{center: width/halves - 1, row: area.row + 1, gap: wideModeGap, boxed: true}
	free := drawBlockPlayer(cv, &area, tr, st, &surface)

	if next, ok := nextItem(st); ok {
		lines := trackLines(&next, &surface)

		drawNextLabel(cv, row, &surface)
		drawNextBlock(cv, free, end, row+1, lines[:blockRows-1])
	}

	drawSourceLine(cv, free[blockRows-1], end, row+blockRows, st, vw, &surface)
}

// drawArt draws the cover art placeholder. Without a current track it shows the note glyph in
// its middle.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the first row of the art.
//   - st: the playback state.
//   - pal: the styles to draw with.
func drawArt(cv *canvas.Canvas, row int, st *playback.State, pal *palette) {
	cv.Fill(artCol, row, artWidth, artRows, pal.art)

	if _, ok := current(st); !ok {
		note := pal.style(theme.TextDim, theme.ArtPlaceholder, false)

		cv.Text(artCol+(artWidth-1)/halves, row+(artRows-1)/halves, glyphNote, note, 1)
	}
}

// drawSourceLine draws the current track's source right-aligned to end: its status mark in the
// status color and its name. A source the sidebar does not list shows its kind with the mark of
// a source not checked yet. Nothing shows without a current track or the room for the mark and
// a cell of the name.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - start: the leftmost column the line may use.
//   - end: the column just right of the line.
//   - row: the row to draw on.
//   - st: the playback state.
//   - vw: the TUI state, which holds the sources and their status.
//   - pal: the styles on the panel's surface.
func drawSourceLine(cv *canvas.Canvas, start, end, row int, st *playback.State, vw *view, pal *palette) {
	item, ok := current(st)
	room := end - start - 1 - sourceMarkGap

	if !ok || room <= 0 {
		return
	}

	name, status := sourceLabel(item.Source), StatusUnchecked

	for i := range vw.lineup {
		if vw.lineup[i].key == item.Source {
			name, status = vw.lineup[i].name, vw.lineup[i].status

			break
		}
	}

	look := lookOf(status)
	text := canvas.Fit(name, room)
	col := end - canvas.Width(text)

	cv.Text(col, row, text, pal.dim, -1)
	cv.Text(col-sourceMarkGap-1, row, look.mark, pal.style(look.tone, theme.Surface, false), 1)
}
