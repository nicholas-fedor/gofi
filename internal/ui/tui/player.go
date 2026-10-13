// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Glyphs from the design's glyph inventory.
const (
	glyphShuffle    = "⇄"
	glyphPrevBar    = "▏"
	glyphPrev       = "◀"
	glyphNext       = "▶"
	glyphNextBar    = "▕"
	glyphPauseLeft  = "▐"
	glyphPauseRight = "▌"
	glyphPlay       = "▶"
	glyphRepeat     = "↻"
	glyphRepeatOne  = "↻1"
	glyphNote       = "♪"
	glyphFill       = "━"
	glyphKnob       = "●"
	glyphTrack      = "─"
	glyphRule       = "─"
	separator       = " · "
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
func drawInfoLine(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *palette) {
	item, ok := current(st)
	if !ok {
		text := canvas.Fit(idleTitle, width)
		cv.Text(col+centered(width, canvas.Width(text)), row, text, pal.mutedBold, -1)

		return
	}

	title := canvas.Fit(item.Title, width)
	artist := ""

	if rest := width - canvas.Width(title); item.Artist != "" && rest > canvas.Width(separator) {
		artist = canvas.Fit(separator+item.Artist, rest)
	}

	start := col + centered(width, canvas.Width(title)+canvas.Width(artist))
	written := cv.Text(start, row, title, pal.title, -1)

	cv.Text(start+written, row, artist, pal.muted, -1)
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
	cv *canvas.Canvas, area *rect, tr transport, st *playback.State, marks *favoriteMarks, pal *palette,
) [blockRows]int {
	drawTransport(cv, tr, st, pal)

	volumeEnd := tr.end(st.Repeat)
	if _, ok := current(st); ok {
		col := tr.followCol()

		volumeEnd = col + cv.Text(col, tr.row, volumeText(st.Volume), pal.muted, -1)
		cv.Mark(col, tr.row, volumeEnd-col, 1, volumeZone{})
	}

	drawInfoBlock(cv, area.col, area.row, infoEnds(tr), st, marks, pal)
	drawProgress(cv, area.col, area.row+blockRows, area.width, st, pal)

	return [blockRows]int{tr.boxesEnd() + gutter, volumeEnd + gutter, tr.boxesEnd() + gutter}
}

// infoEnds returns where the rows of a block player's info block end, keeping a gutter from the
// controls beside them: every row ends at the shuffle box where the controls have the mode boxes,
// and otherwise the title and album rows end at the play/pause button, and the artist row at the
// shuffle control.
//
// Parameters:
//   - tr: the controls beside the block.
//
// Returns:
//   - [blockRows]int: the column just right of the space for each row.
func infoEnds(tr transport) [blockRows]int {
	if tr.modes {
		end := tr.shuffleStart() - gutter

		return [blockRows]int{end, end, end}
	}

	return [blockRows]int{tr.buttonStart() - gutter, tr.shuffleCol() - gutter, tr.buttonStart() - gutter}
}

// insetBlock returns the info area and the boxed controls of a block player that keeps inset
// cells free at each side of the window, as the compact and mini layouts do. From modeBoxMinWidth
// columns the controls box shuffle and repeat too.
//
// Parameters:
//   - width: the window width.
//   - row: the first info row.
//   - center: the column the play/pause button is centered on.
//
// Returns:
//   - rect: the info area, from the inset to the inset at the right.
//   - transport: the controls, on the block's middle row.
func insetBlock(width, row, center int) (rect, transport) {
	inset := playerInset(width)

	return rect{col: inset, row: row, width: width - inset - inset, height: blockRows + 1},
		transport{center: center, row: row + 1, gap: modeGap, boxed: true, modes: width >= modeBoxMinWidth}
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
	cv *canvas.Canvas, col, row int, ends [blockRows]int, st *playback.State, marks *favoriteMarks, pal *palette,
) {
	item, ok := current(st)
	if !ok {
		cv.Text(col, row, canvas.Fit(idleTitle, ends[0]-col), pal.mutedBold, -1)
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
			cv.Text(col, row+i, canvas.Fit(line.text, ends[i]-col), line.style, -1)

			continue
		}

		written := cv.Text(col, row+i, canvas.Fit(line.text, ends[i]-col-margin), line.style, -1)
		cv.Text(col+written+1, row+i, glyphFavorite, pal.accent, 1)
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
func drawNextBlock(cv *canvas.Canvas, starts [blockRows]int, end, row int, lines []segment) {
	for i, line := range lines {
		text := canvas.Fit(line.text, end-starts[i])
		width := canvas.Width(text)

		cv.Text(end-width, row+i, text, line.style, -1)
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
//   - [blockRows]segment: the bold title, the muted artist and the dim "Album · Year".
func trackLines(item *playback.Item, pal *palette) [blockRows]segment {
	var parts []string

	if item.Album != "" {
		parts = append(parts, item.Album)
	}

	if item.Year > 0 {
		parts = append(parts, strconv.Itoa(item.Year))
	}

	return [blockRows]segment{
		{style: pal.title, text: item.Title},
		{style: pal.muted, text: item.Artist},
		{style: pal.dim, text: strings.Join(parts, separator)},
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
func drawProgress(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *palette) {
	if _, live := radioCurrent(st); live {
		drawLiveRow(cv, col, row, width, st, pal)

		return
	}

	// The bar sits between the times, with a blank cell on each side, and keeps at least one cell.
	right := clock(st.Duration)
	texts, style := elapsedTexts(st, pal, clock(st.Position))
	left := fitted(texts, width-canvas.Width(right)-1-1)
	start, end := col+canvas.Width(left)+1, col+width-canvas.Width(right)-1

	length := end - start
	if length <= 0 {
		return
	}

	if _, ok := current(st); !ok {
		cv.Text(start, row, strings.Repeat(glyphTrack, length), pal.track, -1)

		return
	}

	if st.Duration > 0 {
		cv.Mark(start, row, length, 1, seekZone{})
	}

	cv.Text(col, row, left, style, -1)
	cv.Text(end+1, row, right, pal.muted, -1)

	knob := 0

	if st.Duration > 0 {
		frac := min(max(float64(st.Position)/float64(st.Duration), 0), 1)

		knob = min(int(math.Round(frac*float64(length))), length-1)
	}

	cv.Text(start, row, strings.Repeat(glyphFill, knob), pal.fill, -1)
	cv.Text(start+knob, row, glyphKnob, pal.text, 1)
	cv.Text(start+knob+1, row, strings.Repeat(glyphTrack, length-knob-1), pal.track, -1)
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
	return max((span-width+1)/halves, 0)
}

// clock formats d as m:ss, or h:mm:ss from one hour.
//
// Parameters:
//   - d: the duration. Negative durations show as zero.
//
// Returns:
//   - string: the formatted duration.
func clock(d time.Duration) string {
	d = max(d, 0)

	hours := int(d / time.Hour)
	minutes := int(d % time.Hour / time.Minute)
	seconds := int(d % time.Minute / time.Second)

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}

	return fmt.Sprintf("%d:%02d", minutes, seconds)
}
