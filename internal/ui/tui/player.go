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

// controlsRight is what the right end of the controls row shows.
type controlsRight int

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
	glyphDot        = "●"
	glyphRule       = "─"
	volumeSteps     = "▁▂▃▄▅"
	separator       = " · "
)

// Control offsets from the left of the controls row, in cells.
const (
	offsetPrev   = 3
	offsetPause  = 7
	offsetPlay   = 8
	offsetNext   = 12
	offsetRepeat = 16
)

// Volume and album row spacing.
const (
	// percent converts a 0 to 1 volume to a percentage.
	percent = 100
	// percentField is the width the volume percentage is right-aligned in.
	percentField = 4
	// noteGap places the note glyph this far left of the volume steps, leaving a blank cell
	// between them.
	noteGap = 2
	// albumGap separates the album from the source.
	albumGap = "  "
)

// What the right end of the controls row shows.
const (
	// rightVolume shows the volume steps and percentage.
	rightVolume controlsRight = iota + 1
	// rightTime shows "elapsed / total", for players without a progress row.
	rightTime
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

// drawTitleRow draws "Title · Artist", dropping the artist first when space runs out.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the row.
//   - row: the row to draw on.
//   - width: the width of the row in cells.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawTitleRow(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *palette) {
	item, ok := current(st)
	if !ok {
		cv.Text(col, row, canvas.Fit("Nothing playing", width), pal.title, width)

		return
	}

	written := cv.Text(col, row, canvas.Fit(item.Title, width), pal.title, width)

	rest := width - written
	if item.Artist != "" && rest > canvas.Width(separator) {
		cv.Text(col+written, row, canvas.Fit(separator+item.Artist, rest), pal.muted, rest)
	}
}

// drawAlbumRow draws "Album · Year  ● Source".
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the row.
//   - row: the row to draw on.
//   - width: the width of the row in cells.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawAlbumRow(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *palette) {
	item, ok := current(st)
	if !ok {
		cv.Text(col, row, canvas.Fit("Pick something from your library", width), pal.dim, width)

		return
	}

	var parts []string

	if item.Album != "" {
		parts = append(parts, item.Album)
	}

	if item.Year > 0 {
		parts = append(parts, strconv.Itoa(item.Year))
	}

	written := 0

	if len(parts) > 0 {
		album := canvas.Fit(strings.Join(parts, separator)+albumGap, width)

		written = cv.Text(col, row, album, pal.dim, width)
	}

	if written < width {
		written += cv.Text(col+written, row, glyphDot, pal.success, width-written)

		source := canvas.Fit(" "+sourceLabel(item.Source), width-written)
		cv.Text(col+written, row, source, pal.dim, width-written)
	}
}

// drawProgressRow draws "elapsed ━━━●─── total" with one cell before the total.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row to draw on.
//   - width: the width of the row in cells.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawProgressRow(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *palette) {
	drawProgressBar(cv, col, row, width, 1, st, pal)
}

// drawProgressBar draws "elapsed ━━━●─── total".
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row to draw on.
//   - width: the width of the row in cells.
//   - rightGap: the empty cells between the bar and the total time.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawProgressBar(
	cv *canvas.Canvas, col, row, width, rightGap int, st *playback.State, pal *palette,
) {
	// The bar sits between the elapsed and total times, rightGap cells before the total.
	left, right := clock(st.Position), clock(st.Duration)
	lw, rw := canvas.Width(left), canvas.Width(right)

	cv.Text(col, row, left, pal.muted, width)
	cv.Text(col+width-rw, row, right, pal.muted, rw)

	start, end := col+lw+1, col+width-rw-rightGap

	length := end - start
	if length <= 0 {
		return
	}

	knob := 0

	if st.Duration > 0 {
		frac := min(max(float64(st.Position)/float64(st.Duration), 0), 1)

		knob = min(int(math.Round(frac*float64(length))), length-1)
	}

	for i := range length {
		switch {
		case i < knob:
			cv.Text(start+i, row, glyphFill, pal.fill, 1)
		case i == knob:
			cv.Text(start+i, row, glyphKnob, pal.text, 1)
		default:
			cv.Text(start+i, row, glyphTrack, pal.track, 1)
		}
	}
}

// drawControlsRow draws the transport controls and the volume or time.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the row.
//   - row: the row to draw on.
//   - width: the width of the row in cells.
//   - st: the playback state to show.
//   - right: what the right end of the row shows.
//   - pal: the styles to draw with.
func drawControlsRow(
	cv *canvas.Canvas, col, row, width int, st *playback.State, right controlsRight, pal *palette,
) {
	// The shuffle glyph lights up while shuffle is on.
	shuffle := pal.dim
	if st.Shuffle {
		shuffle = pal.accent
	}

	cv.Text(col, row, glyphShuffle, shuffle, width)
	cv.Text(col+offsetPrev, row, glyphPrevBar+glyphPrev, pal.text, width-offsetPrev)

	if st.Status == playback.StatusPlaying {
		pause := glyphPauseLeft + " " + glyphPauseRight
		cv.Text(col+offsetPause, row, pause, pal.accent, width-offsetPause)
	} else {
		cv.Text(col+offsetPlay, row, glyphPlay, pal.accent, width-offsetPlay)
	}

	cv.Text(col+offsetNext, row, glyphNext+glyphNextBar, pal.text, width-offsetNext)

	repeat, repeatStyle := glyphRepeat, pal.dim

	switch st.Repeat {
	case playback.RepeatAll:
		repeatStyle = pal.accent
	case playback.RepeatOne:
		repeat, repeatStyle = glyphRepeatOne, pal.accent
	case playback.RepeatOff:
		// Off keeps the dim repeat glyph.
	default:
		// Unknown modes draw like off.
	}

	cv.Text(col+offsetRepeat, row, repeat, repeatStyle, width-offsetRepeat)

	switch right {
	case rightTime:
		text := clock(st.Position) + " / " + clock(st.Duration)
		cv.Text(col+width-canvas.Width(text), row, text, pal.muted, -1)
	case rightVolume:
		drawVolume(cv, col+width, row, st.Volume, 1, pal)
	default:
		// Other values leave the right end empty.
	}
}

// drawVolume draws "♪ ▁▂▃▄▅  72%" ending just before column end.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column just right of the percentage.
//   - row: the row to draw on.
//   - volume: the volume from 0 to 1.
//   - gap: the empty cells between the steps and the percentage field.
//   - pal: the styles to draw with.
func drawVolume(cv *canvas.Canvas, end, row int, volume float64, gap int, pal *palette) {
	pct := fmt.Sprintf("%d%%", int(math.Round(volume*percent)))
	cv.Text(end-canvas.Width(pct), row, pct, pal.muted, -1)

	steps := []rune(volumeSteps)
	start := end - percentField - gap - len(steps)
	filled := int(math.Round(volume * float64(len(steps))))

	for i, step := range steps {
		style := pal.track
		if i < filled {
			style = pal.accent
		}

		cv.Text(start+i, row, string(step), style, 1)
	}

	cv.Text(start-noteGap, row, glyphNote, pal.muted, 1)
}

// drawArt draws the cover art area. Without art it is the placeholder color.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the art.
//   - row: the top row of the art.
//   - pal: the styles to draw with.
func drawArt(cv *canvas.Canvas, col, row int, pal *palette) {
	cv.Fill(col, row, artCols, artRows, pal.art)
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
