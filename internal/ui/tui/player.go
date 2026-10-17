// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"math"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Glyphs of the transport controls and the progress bar, from the design's glyph inventory.
const (
	glyphPrevBar    = "▏"
	glyphPrev       = "◀"
	glyphNext       = "▶"
	glyphNextBar    = "▕"
	glyphPauseLeft  = "▐"
	glyphPauseRight = "▌"
	glyphRepeatOne  = "↻1"
	glyphFill       = "━"
	glyphKnob       = "●"
	glyphTrack      = "─"
)

// Player text and geometry.
const (
	// blockRows is the height of the track info block and of the boxed controls beside it.
	blockRows = 3
	// idleTitle takes the title's place when nothing is current.
	idleTitle = "Nothing playing"
	// idleHint takes the album's place when nothing is current.
	idleHint = "Pick something from your library"
)

// current returns the entry being heard.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - playback.Item: the current item, or the zero item.
//   - bool: whether an entry is current.
func current(st *playback.State) (playback.Item, bool) {
	idx := st.Index()
	if idx < 0 {
		return playback.Item{}, false
	}

	item := st.Queue[idx].Item

	// A radio station shows what is on air as the title, with the station in the artist's place.
	if st.StreamTitle != "" {
		item.Title, item.Artist = st.StreamTitle, item.Title
	}

	return item, true
}

// nextItem returns the entry that plays after the current one.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - playback.Item: the next item, or the zero item.
//   - bool: whether an entry is current and another one follows it.
func nextItem(st *playback.State) (playback.Item, bool) {
	if _, ok := current(st); !ok {
		return playback.Item{}, false
	}

	next := upNext(st)
	if len(next) == 0 {
		return playback.Item{}, false
	}

	return next[0].Item, true
}

// drawInfoLine draws "Title · Artist" centered in a span, dropping the artist first when
// space runs out.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the span.
//   - row: the row to draw on.
//   - width: the width of the span in cells.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawInfoLine(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *style.Palette) {
	item, ok := current(st)
	if !ok {
		text := canvas.Fit(idleTitle, width)
		cv.Text(col+centered(width, canvas.Width(text)), row, text, pal.MutedBold, -1)

		return
	}

	title := canvas.Fit(item.Title, width)
	artist := ""

	if rest := width - canvas.Width(title); item.Artist != "" && rest > canvas.Width(style.Separator) {
		artist = canvas.Fit(style.Separator+item.Artist, rest)
	}

	start := col + centered(width, canvas.Width(title)+canvas.Width(artist))
	written := cv.Text(start, row, title, pal.Title, -1)

	cv.Text(start+written, row, artist, pal.Muted, -1)
}

// drawBlockPlayer draws the player of the wide layouts: the track info block at the left of
// area, the boxed controls tr places with the volume after them, and the progress row below the
// block across area.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the info area. The block starts at its left column on its first row, and the
//     progress row spans its width on the row below the block.
//   - tr: where the controls go, on the block's middle row.
//   - st: the playback state to show.
//   - marks: whether the current item is a favorite, which marks its title.
//   - pal: the styles to draw with.
//
// Returns:
//   - [blockRows]int: the first column right of the controls on each info row, past the
//     gutter, where a block beside them may start.
func drawBlockPlayer(
	cv *canvas.Canvas, area *layout.Rect, tr transport, st *playback.State, marks *favoriteMarks, icons *modeIcons,
	pal *style.Palette,
) [blockRows]int {
	drawTransport(cv, tr, st, icons, pal)

	volumeEnd := tr.end(st.Repeat)
	if _, ok := current(st); ok {
		col := tr.followCol()

		volumeEnd = col + cv.Text(col, tr.row, volumeText(st.Volume), pal.Muted, -1)
		cv.Mark(col, tr.row, volumeEnd-col, 1, volumeZone{})
	}

	drawInfoBlock(cv, area.Col, area.Row, infoEnds(tr), st, marks, pal)
	drawProgress(cv, area.Col, area.Row+blockRows, area.Width, st, pal)

	return [blockRows]int{tr.buttonEnd() + gutter, volumeEnd + gutter, tr.buttonEnd() + gutter}
}

// infoEnds returns where the rows of a block player's info block end, keeping a gutter from the
// controls beside them: the title and album rows end at the play/pause button, and the artist
// row at the shuffle control.
//
// Parameters:
//   - tr: the controls beside the block.
//
// Returns:
//   - [blockRows]int: the column just right of the space for each row.
func infoEnds(tr transport) [blockRows]int {
	return [blockRows]int{tr.buttonStart() - gutter, tr.shuffleCol() - gutter, tr.buttonStart() - gutter}
}

// insetBlock returns the info area and the boxed controls of a block player that keeps inset
// cells free at each side of the window, as the compact and mini layouts do. From modeIconMinWidth
// columns shuffle and repeat are icons.
//
// Parameters:
//   - width: the window width.
//   - row: the first info row.
//   - center: the column the play/pause button is centered on.
//
// Returns:
//   - layout.Rect: the info area, from the inset to the inset at the right.
//   - transport: the controls, on the block's middle row.
func insetBlock(width, row, center int) (layout.Rect, transport) {
	inset := playerInset(width)

	return layout.Rect{Col: inset, Row: row, Width: width - inset - inset, Height: blockRows + 1},
		transport{center: center, row: row + 1, gap: modeGap, boxed: true, icons: width >= modeIconMinWidth}
}

// drawInfoBlock draws the title, artist and "Album · Year" rows from col, each cut to end
// before its column in ends. A favorite's title, or a favorite station's name, is followed by the
// favorite's mark a space after it, in the accent. While nothing is current, the idle title takes
// the title's row and the idle hint the album's, as drawIdleHint lays it out.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the block.
//   - row: the title row.
//   - ends: the column just right of the space for each row.
//   - st: the playback state to show.
//   - marks: whether the current item is a favorite.
//   - pal: the styles to draw with.
func drawInfoBlock(
	cv *canvas.Canvas, col, row int, ends [blockRows]int, st *playback.State, marks *favoriteMarks, pal *style.Palette,
) {
	item, ok := current(st)
	if !ok {
		cv.Text(col, row, canvas.Fit(idleTitle, ends[0]-col), pal.MutedBold, -1)
		drawIdleHint(cv, col, row, ends, pal)

		return
	}

	raw := queued(st)
	marked := -1

	if marks.playingIs(&raw) {
		marked = 0
		if raw.Title != item.Title {
			// A station's name moves to the artist's row while its stream names what is on air.
			marked = 1
		}
	}

	for i, line := range trackLines(&item, pal) {
		if i != marked {
			cv.Text(col, row+i, canvas.Fit(line.Text, ends[i]-col), line.Style, -1)

			continue
		}

		written := cv.Text(col, row+i, canvas.Fit(line.Text, ends[i]-col-layout.Margin), line.Style, -1)
		cv.Text(col+written+1, row+i, style.GlyphFavorite, pal.Accent, 1)
	}
}

// drawNextBlock draws the rows of the next track right-aligned to end from row down, mirrored
// against the info block, each starting no further left than its column in starts. Each row's
// text opens the Queue view.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - starts: the leftmost column each row may use.
//   - end: the column just right of the block.
//   - row: the first row.
//   - lines: the rows to draw, at most blockRows of them.
func drawNextBlock(cv *canvas.Canvas, starts [blockRows]int, end, row int, lines []style.Segment) {
	for i, line := range lines {
		text := canvas.Fit(line.Text, end-starts[i])
		width := canvas.Width(text)

		cv.Text(end-width, row+i, text, line.Style, -1)
		cv.Mark(end-width, row+i, width, 1, queueViewZone{})
	}
}

// trackLines returns the three rows of a track's info block with their styles.
//
// Parameters:
//   - item: the track.
//   - pal: the styles to draw with.
//
// Returns:
//   - [blockRows]style.Segment: the bold title, the muted artist and the dim "Album · Year".
func trackLines(item *playback.Item, pal *style.Palette) [blockRows]style.Segment {
	var parts []string

	if item.Album != "" {
		parts = append(parts, item.Album)
	}

	if item.Year > 0 {
		parts = append(parts, strconv.Itoa(item.Year))
	}

	return [blockRows]style.Segment{
		{Style: pal.Title, Text: item.Title},
		{Style: pal.Muted, Text: item.Artist},
		{Style: pal.Dim, Text: strings.Join(parts, style.Separator)},
	}
}

// drawProgress draws "elapsed ━━━●─── total" across a span. Without a current track it draws
// the empty bar alone, and a radio station, which has no length, draws the live row instead. The
// bar of a track with a length seeks when clicked or dragged. While the track opens, the loading
// mark takes the elapsed time's place, in the accent.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row to draw on.
//   - width: the width of the span in cells.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawProgress(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *style.Palette) {
	if _, live := radioCurrent(st); live {
		drawLiveRow(cv, col, row, width, st, pal)

		return
	}

	// The bar sits between the times, with a blank cell on each side, and keeps at least one cell.
	right := format.Clock(st.Duration)
	texts, paint := elapsedTexts(st, pal, format.Clock(st.Position))
	left := style.FirstFit(texts, width-canvas.Width(right)-1-1)
	start, end := col+canvas.Width(left)+1, col+width-canvas.Width(right)-1

	length := end - start
	if length <= 0 {
		return
	}

	if _, ok := current(st); !ok {
		cv.Text(start, row, strings.Repeat(glyphTrack, length), pal.Track, -1)

		return
	}

	if st.Duration > 0 {
		cv.Mark(start, row, length, 1, seekZone{})
	}

	cv.Text(col, row, left, paint, -1)
	cv.Text(end+1, row, right, pal.Muted, -1)

	knob := 0

	if st.Duration > 0 {
		frac := min(max(float64(st.Position)/float64(st.Duration), 0), 1)

		knob = min(int(math.Round(frac*float64(length))), length-1)
	}

	cv.Text(start, row, strings.Repeat(glyphFill, knob), pal.Fill, -1)
	cv.Text(start+knob, row, glyphKnob, pal.Text, 1)
	cv.Text(start+knob+1, row, strings.Repeat(glyphTrack, length-knob-1), pal.Track, -1)
}

// centered returns how far into a span text of a given width starts when centered, leaving
// any odd cell on the left.
//
// Parameters:
//   - span: the width of the span in cells.
//   - width: the width of the text in cells.
//
// Returns:
//   - int: the offset of the text from the start of the span.
func centered(span, width int) int {
	return max((span-width+1)/layout.Halves, 0)
}
