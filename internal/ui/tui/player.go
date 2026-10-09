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
		cv.Text(col+centered(width, canvas.Width(text)), row, text, pal.title, -1)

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

// drawBlockPlayer draws the player of the wide layouts: the track info block on the left, the
// boxed controls around center with the volume after them, and the progress row below.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the first info row.
//   - center: the column the play/pause button is centered on.
//   - inset: the empty cells at each side of the info block and the progress row.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
//
// Returns:
//   - [blockRows]int: the first column right of the controls on each info row, past the
//     gutter, where a block beside them may start.
func drawBlockPlayer(cv *canvas.Canvas, row, center, inset int, st *playback.State, pal *palette) [blockRows]int {
	tr := transport{center: center, row: row + 1, boxed: true}
	drawTransport(cv, tr, st, pal)

	volumeEnd := tr.end(st.Repeat)
	if _, ok := current(st); ok {
		col := volumeEnd + modeGap

		volumeEnd = col + cv.Text(col, tr.row, volumeText(st.Volume), pal.muted, -1)
	}

	ends := [blockRows]int{tr.buttonStart() - gutter, tr.shuffleCol() - gutter, tr.buttonStart() - gutter}
	drawInfoBlock(cv, inset, row, ends, st, pal)
	drawProgress(cv, inset, row+blockRows, cv.Width()-inset-inset, st, pal)

	return [blockRows]int{tr.buttonEnd() + gutter, volumeEnd + gutter, tr.buttonEnd() + gutter}
}

// drawInfoBlock draws the title, artist and "Album · Year" rows from col, each cut to end
// before its column in ends.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the block.
//   - row: the title row.
//   - ends: the column just right of the space for each row.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawInfoBlock(cv *canvas.Canvas, col, row int, ends [blockRows]int, st *playback.State, pal *palette) {
	item, ok := current(st)
	if !ok {
		cv.Text(col, row, canvas.Fit(idleTitle, ends[0]-col), pal.title, -1)
		cv.Text(col, row+blockRows-1, canvas.Fit(idleHint, ends[blockRows-1]-col), pal.dim, -1)

		return
	}

	for i, line := range trackLines(&item, pal) {
		cv.Text(col, row+i, canvas.Fit(line.text, ends[i]-col), line.style, -1)
	}
}

// drawNextBlock draws the title, artist and "Album · Year" rows of item right-aligned to end,
// each starting no further left than its column in starts.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - starts: the leftmost column each row may use.
//   - end: the column just right of the block.
//   - row: the title row.
//   - item: the track to show.
//   - pal: the styles to draw with.
func drawNextBlock(cv *canvas.Canvas, starts [blockRows]int, end, row int, item *playback.Item, pal *palette) {
	for i, line := range trackLines(item, pal) {
		text := canvas.Fit(line.text, end-starts[i])
		cv.Text(end-canvas.Width(text), row+i, text, line.style, -1)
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
// the empty bar alone.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row to draw on.
//   - width: the width of the span in cells.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawProgress(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *palette) {
	// The bar sits between the times, with a blank cell on each side.
	left, right := clock(st.Position), clock(st.Duration)
	start, end := col+canvas.Width(left)+1, col+width-canvas.Width(right)-1

	length := end - start
	if length <= 0 {
		return
	}

	if _, ok := current(st); !ok {
		cv.Text(start, row, strings.Repeat(glyphTrack, length), pal.track, -1)

		return
	}

	cv.Text(col, row, left, pal.muted, -1)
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

// sourceLabel is the display name of a source.
//
// Parameters:
//   - source: the source name.
//
// Returns:
//   - string: the display name, or the name capitalized when the source is not known.
func sourceLabel(source string) string {
	// Remote sources are keyed as the server software and the source ID, such as navidrome:3.
	source, _, _ = strings.Cut(source, ":")

	switch source {
	case "local":
		return "Local"
	case "navidrome":
		return "Navidrome"
	case "subsonic":
		return "Subsonic"
	case "jellyfin":
		return "Jellyfin"
	case "plex":
		return "Plex"
	case "radio":
		return "Internet radio"
	case "":
		return "Unknown"
	default:
		return strings.ToUpper(source[:1]) + source[1:]
	}
}
