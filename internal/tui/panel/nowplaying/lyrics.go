// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// lyricsZone is the lyrics page's text, which the wheel scrolls while the lyrics are not synced.
type lyricsZone struct{}

// lyricRow is one row of lyrics as the page draws it, which is a line, or a part of a line too long
// for the page.
type lyricRow struct {
	// text is the row's words, or "" for a break between verses.
	text string
	// line is the index of the row's line in the lyrics.
	line int
}

// Lyrics page geometry and copy, from the 120x36 lyrics board. Offsets count from the inside of the
// panel's border.
const (
	// lyricsRow is the row of the first line of lyrics, where the details start on the details
	// page.
	lyricsRow = detailRow
	// followRows is how many rows of synced lyrics the page keeps above the line sung.
	followRows = 3
	// loadingLyrics follows style.GlyphLoading while the lyrics load.
	loadingLyrics = " loading lyrics"
	// noLyrics is the note of a track without lyrics.
	noLyrics = "No lyrics for this track"
	// lyricsFailed follows style.GlyphFailed when the lyrics did not load.
	lyricsFailed = " lyrics did not load"
)

// drawLyrics draws the lyrics page below the current track's title, artist, and album.
//
// A note shows in place of the lyrics while they load, when they did not load, and for a track
// without them. The line sung of synced lyrics is bold in the accent, with the lines sung before it
// dim, and the page keeps 3 rows above it while it moves down the track. Lyrics that are not synced
// scroll as the keys and the wheel move them.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - position: how far the current track has played.
//   - shown: the lyrics the view has for the track.
//   - pal: the styles to draw with.
func drawLyrics(cv *canvas.Canvas, inside *layout.Rect, position time.Duration, shown *words, pal *style.Palette) {
	page := lyricsPage(inside)
	if page.Height <= 0 || page.Width <= 0 {
		return
	}

	switch {
	case !shown.loaded:
		cv.Text(page.Col, page.Row, canvas.Fit(style.GlyphLoading+loadingLyrics, page.Width), pal.Dim, -1)
	case shown.err != nil:
		failed := pal.Style(theme.Error, theme.Background, false)

		cv.Text(page.Col, page.Row, canvas.Fit(style.GlyphFailed+lyricsFailed, page.Width), failed, -1)
	case len(shown.lyrics.Lines) == 0:
		cv.Text(page.Col, page.Row, canvas.Fit(noLyrics, page.Width), pal.Dim, -1)
	default:
		drawLyricRows(cv, &page, &shown.lyrics, position, shown.scroll, pal)
	}
}

// drawLyricRows draws the rows of lyrics that fit the page, from the first row the page shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - page: where the lyrics go.
//   - lyrics: the lyrics.
//   - position: how far the current track has played.
//   - scroll: how many rows of lyrics that are not synced scroll above the page.
//   - pal: the styles to draw with.
func drawLyricRows(
	cv *canvas.Canvas, page *layout.Rect, lyrics *catalog.Lyrics, position time.Duration, scroll int,
	pal *style.Palette,
) {
	rows := rowsOf(lyrics, page.Width)
	sung := lyrics.LineAt(position)
	first := lyricsTop(rows, sung, scroll, page.Height)

	for i, row := range rows[first:min(first+page.Height, len(rows))] {
		paint := pal.Text

		switch {
		case sung < 0:
			// Before the first line, and in lyrics that are not synced, every line reads alike.
		case row.line == sung:
			paint = pal.AccentBold
		case row.line < sung:
			paint = pal.Dim
		default:
			// The lines still to come read as the text does.
		}

		cv.Text(page.Col, page.Row+i, row.text, paint, -1)
	}

	cv.Mark(page.Col, page.Row, page.Width, page.Height, lyricsZone{})
}

// lyricsPage returns where the lyrics go. That is from the info column to the end of the text, and
// from the row of the first line down to the row above the bottom border's row.
//
// Parameters:
//   - inside: the inside of the panel.
//
// Returns:
//   - layout.Rect: the page, empty where the panel leaves no room.
func lyricsPage(inside *layout.Rect) layout.Rect {
	col, row := inside.Col+infoCol, inside.Row+lyricsRow

	return layout.Rect{
		Col: col, Row: row, Width: max(inside.Col+inside.Width-endInset-col, 0),
		Height: max(inside.Row+inside.Height-1-row, 0),
	}
}

// rowsOf returns the rows lyrics take on a page width cells wide, with each line wrapped between
// its words.
//
// Parameters:
//   - lyrics: the lyrics.
//   - width: the page's width.
//
// Returns:
//   - []lyricRow: the rows, in order.
func rowsOf(lyrics *catalog.Lyrics, width int) []lyricRow {
	rows := make([]lyricRow, 0, len(lyrics.Lines))

	for i, line := range lyrics.Lines {
		for _, text := range canvas.Wrap(line.Text, width) {
			rows = append(rows, lyricRow{text: text, line: i})
		}
	}

	return rows
}

// lyricsTop returns the first row of lyrics the page shows.
//
// Synced lyrics keep 3 rows above the first row of the line sung, and lyrics that are not synced
// start where they scroll to. Either way the page shows no blank rows past the last row while the
// lyrics fill it.
//
// Parameters:
//   - rows: the rows of the lyrics.
//   - sung: the index of the line sung, or -1 before the first line and for lyrics that are not
//     synced.
//   - scroll: how many rows of lyrics that are not synced scroll above the page.
//   - height: how many rows the page shows.
//
// Returns:
//   - int: the index of the first row shown.
func lyricsTop(rows []lyricRow, sung, scroll, height int) int {
	top := scroll

	if sung >= 0 {
		top = 0

		for i, row := range rows {
			if row.line == sung {
				top = i - followRows

				break
			}
		}
	}

	return max(min(top, len(rows)-height), 0)
}
