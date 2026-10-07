// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Compact layout geometry, from the 80x24 design board.
const (
	// compactTop is the first row of the main panel, below the header and the tab strip.
	compactTop = 2
	// compactPlayerRows is the player area: the divider and three rows.
	compactPlayerRows = 4
	// compactTitleCol is the first column of the title, right of the play button.
	compactTitleCol = 6
	// compactTransport is how far left of the right edge the transport controls start.
	compactTransport = 36
	// compactTimeCol is the first column of the elapsed time.
	compactTimeCol = 3
	// compactGap is the space before the total time and the volume percentage.
	compactGap = 2
	// compactPlayCol is where the play glyph goes when paused, centered on the pause glyph.
	compactPlayCol = 3
	// Control offsets from the start of the compact transport controls.
	compactPrev = 4
	// compactNext is the offset of the next control.
	compactNext = 9
	// compactRepeat is the offset of the repeat control.
	compactRepeat = 14
	// compactControlsRow is the player row below the divider holding the controls.
	compactControlsRow = 1
	// compactProgressRow is the player row holding the progress bar.
	compactProgressRow = 2
	// compactInfoRow is the player row holding the album and the next track.
	compactInfoRow = 3
	// nextLabel introduces the next track at the right of the last player row.
	nextLabel = "next "
)

// drawCompact draws the compact layout: the header, the tab strip, the open tab's panel and
// the player.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawCompact(cv *canvas.Canvas, st *playback.State, vw *view, pal *palette) {
	width, height := cv.Width(), cv.Height()

	drawHeader(cv, []string{vw.tab.title()}, pal)
	drawTabs(cv, 1, vw.tab, pal)

	area := rect{col: 0, row: compactTop, width: width, height: height - compactTop - compactPlayerRows}

	switch vw.tab {
	case tabAlbums:
		drawAlbums(cv, &area, st, vw, pal)
	case tabArtists, tabTracks, tabQueue, tabRadio, tabSources:
		drawPanel(cv, &area, &panelSpec{
			title: vw.tab.title(), count: "", footer: "", toolbar: nil, menus: nil, focused: true,
		}, pal)
	default:
		// No other tabs exist.
	}

	drawCompactPlayer(cv, height-compactPlayerRows, st, pal)
}

// compactListRows returns how many list rows fit in the compact layout's panel.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the number of visible rows.
func compactListRows(height int) int {
	return height - compactTop - compactPlayerRows - borderCells - headerRows
}

// drawAlbums draws the Albums panel and its table.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album.
//   - vw: the TUI state, which holds the albums and the cursor.
//   - pal: the styles to draw with.
func drawAlbums(cv *canvas.Canvas, area *rect, st *playback.State, vw *view, pal *palette) {
	visible := area.height - borderCells - headerRows

	vw.albumList.offset = scrolled(vw.albumList.offset, vw.albumList.cursor, visible)

	spec := albumsPanel(len(vw.albums), vw.albumList.offset, visible, pal)
	inside := drawPanel(cv, area, &spec, pal)
	tbl := albumTable(&inside, vw.albums, st, &vw.albumList)

	drawTable(cv, &inside, &tbl, pal)
}

// drawCompactPlayer draws the divider and the three player rows from row down.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the divider row.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawCompactPlayer(cv *canvas.Canvas, row int, st *playback.State, pal *palette) {
	width := cv.Width()
	surface := paletteOn(pal.theme, theme.Surface)

	cv.Fill(0, row, width, compactPlayerRows, surface.base)
	drawRule(cv, 0, row, width, surface.border)
	cv.Text(margin, row, " Now playing ", surface.mutedBold, -1)

	controls := row + compactControlsRow
	transport := width - compactTransport

	if st.Status == playback.StatusPlaying {
		cv.Text(margin, controls, glyphPauseLeft+" "+glyphPauseRight, surface.accent, -1)
	} else {
		cv.Text(compactPlayCol, controls, glyphPlay, surface.accent, 1)
	}

	drawTitleRow(cv, compactTitleCol, controls, transport-compactTitleCol-margin, st, &surface)
	drawCompactTransport(cv, transport, controls, st, &surface)
	drawVolume(cv, width-margin, controls, st.Volume, compactGap, &surface)

	drawProgressBar(cv, compactTimeCol, row+compactProgressRow, width-margin-compactTimeCol, compactGap, st, &surface)

	info := row + compactInfoRow
	nextWidth := drawNextTrack(cv, width-margin, info, st, &surface)
	drawAlbumRow(cv, margin, info, width-margin-margin-nextWidth-margin, st, &surface)
}

// drawCompactTransport draws shuffle, previous, next and repeat starting at col.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row to draw on.
//   - st: the playback state, for shuffle and repeat.
//   - pal: the styles to draw with.
func drawCompactTransport(cv *canvas.Canvas, col, row int, st *playback.State, pal *palette) {
	shuffle := pal.dim
	if st.Shuffle {
		shuffle = pal.accent
	}

	cv.Text(col, row, glyphShuffle, shuffle, 1)
	cv.Text(col+compactPrev, row, glyphPrevBar+glyphPrev, pal.text, -1)
	cv.Text(col+compactNext, row, glyphNext+glyphNextBar, pal.text, -1)

	repeat, style := glyphRepeat, pal.dim

	switch st.Repeat {
	case playback.RepeatAll:
		style = pal.accent
	case playback.RepeatOne:
		repeat, style = glyphRepeatOne, pal.accent
	case playback.RepeatOff:
		// Repeat off keeps the dim glyph.
	default:
		// No other repeat modes exist.
	}

	cv.Text(col+compactRepeat, row, repeat, style, -1)
}

// drawNextTrack draws "next Title" ending just before column end and returns its width.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column just right of the text.
//   - row: the row to draw on.
//   - st: the playback state, whose up next list gives the next title.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the width drawn, or 0 when nothing is up next.
func drawNextTrack(cv *canvas.Canvas, end, row int, st *playback.State, pal *palette) int {
	next := upNext(st)
	if len(next) == 0 {
		return 0
	}

	title := next[0].Item.Title
	width := canvas.Width(nextLabel) + canvas.Width(title)
	start := end - width

	cv.Text(start, row, nextLabel, pal.dim, -1)
	cv.Text(start+canvas.Width(nextLabel), row, title, pal.muted, -1)

	return width
}
