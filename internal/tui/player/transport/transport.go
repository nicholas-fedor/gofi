// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"fmt"
	"math"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Transport places the transport controls on one row, mirrored around the play/pause button:
// shuffle, previous, play/pause, next and repeat.
type Transport struct {
	// Center is the column the play/pause glyph is centered on.
	Center int
	// Row is the row of the controls.
	Row int
	// Gap is the empty cells between a skip control and shuffle or repeat, and between repeat and
	// the volume after it.
	Gap int
	// Boxed draws the play/pause button in a bordered box that also takes the rows above and
	// below Row.
	Boxed bool
	// Icons draws shuffle and repeat as icons two cells wide, each 2 cells from its skip control.
	// They are images where the terminal draws them, and their glyphs otherwise. It goes with
	// Boxed.
	Icons bool
}

// Transport geometry, from the design's controls row.
const (
	// glyphHalf is how far the plain play/pause glyph reaches either side of its center.
	glyphHalf = 1
	// boxHalf is how far the bordered box reaches either side of its center.
	boxHalf = 3
	// skipGap is the empty cells between the play/pause button and each skip control.
	skipGap = 2
	// skipWidth is the width of a skip control: its bar and its arrow.
	skipWidth = 2
	// ModeGap is the gap of the compact and mini players: the empty cells between a skip control
	// and shuffle or repeat, and between repeat and the volume that follows it.
	ModeGap = 3
	// WideModeGap is the gap of the full layout's player, which spreads the controls wider.
	WideModeGap = 6
	// Gutter is the empty cells kept between track text and the controls beside it.
	Gutter = 2
	// repeatSlot is the width of the repeat glyph's place. It fits the widest repeat glyph, the
	// two cells of repeat one. So nothing drawn after the controls moves with the mode.
	repeatSlot = 2
	// percent converts a 0 to 1 volume to a percentage.
	percent = 100
)

// Loading copy, from the loading boards. It follows the reconnecting mark of the live player.
const (
	// loadingText takes the elapsed time's place while the current entry opens.
	loadingText = style.GlyphLoading + " loading"
	// loadingShort is the loading mark alone, where the full text does not fit.
	loadingShort = style.GlyphLoading
)

// ButtonEnd returns the column just right of the play/pause button.
//
// Returns:
//   - int: the column after the box's right side, or after the plain glyph.
func (tr Transport) ButtonEnd() int {
	return tr.Center + tr.half() + 1
}

// ButtonStart returns the first column of the play/pause button.
//
// Returns:
//   - int: the column of the box's left side, or of the plain glyph's left half.
func (tr Transport) ButtonStart() int {
	return tr.Center - tr.half()
}

// End returns the column just right of the repeat glyph a mode draws, or of the repeat icon.
//
// Parameters:
//   - mode: the repeat mode, whose glyph may be wider than one cell.
//
// Returns:
//   - int: the column after the controls.
func (tr Transport) End(mode queue.Repeat) int {
	if tr.Icons {
		return tr.iconsEnd()
	}

	return tr.repeatStart() + canvas.Width(repeatGlyph(mode))
}

// FollowCol returns the first column of what follows the controls on their row, such as the
// volume: gap cells after the plain repeat glyph, or after the repeat icon. The plain repeat one
// glyph takes the first cell of that gap, so what follows keeps its column in every repeat mode.
//
// Returns:
//   - int: the column.
func (tr Transport) FollowCol() int {
	if tr.Icons {
		return tr.iconsEnd() + tr.Gap
	}

	return tr.repeatStart() + canvas.Width(style.GlyphRepeat) + tr.Gap
}

// half returns how far the play/pause button reaches either side of its center.
//
// Returns:
//   - int: the half width of the box or of the plain glyph.
func (tr Transport) half() int {
	if tr.Boxed {
		return boxHalf
	}

	return glyphHalf
}

// nextCol returns the first column of the next track control.
//
// Returns:
//   - int: the column.
func (tr Transport) nextCol() int {
	return tr.ButtonEnd() + skipGap
}

// prevCol returns the first column of the previous track control.
//
// Returns:
//   - int: the column.
func (tr Transport) prevCol() int {
	return tr.ButtonStart() - skipGap - skipWidth
}

// slotEnd returns the column just right of the repeat glyph's slot, or of the repeat icon, which
// is as wide. The column is the same in every repeat mode.
//
// Returns:
//   - int: the column after the slot.
func (tr Transport) slotEnd() int {
	return tr.repeatStart() + repeatSlot
}

// Draw draws the controls tr places, each of which a click works.
//
// Without a current track the skip controls are dim and the button is muted. A radio station dims
// the previous control, since a live stream cannot go back. It dims the next control too while no
// entry follows it. Shuffle and repeat take the accent while they are on. Where tr has icons, their
// pictures cover their glyphs when the screen draws pictures.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - tr: where the controls go.
//   - st: the playback state, for the status, shuffle and repeat.
//   - icons: the pictures of the mode icons, or nil to keep the glyphs.
//   - pal: the styles to draw with.
func Draw(
	cv *canvas.Canvas, tr Transport, st *playback.State, icons *artwork.ModeIcons, pal *style.Palette,
) {
	skips, button, frame := pal.Text, pal.Accent, pal.Accent

	if _, ok := st.NowPlaying(); !ok {
		skips, button, frame = pal.Dim, pal.Muted, pal.Border
	}

	prev, next := skips, skips
	if _, live := stations.Current(st); live {
		prev = pal.Dim

		if _, more := st.Next(); !more {
			next = pal.Dim
		}
	}

	modes := modeStyles(tr, st, pal)

	cv.Text(tr.ShuffleCol(), tr.Row, style.GlyphShuffle, modes.shuffle, 1)
	cv.Text(tr.prevCol(), tr.Row, style.GlyphPrevBar+style.GlyphPrev, prev, skipWidth)
	cv.Text(tr.nextCol(), tr.Row, style.GlyphNext+style.GlyphNextBar, next, skipWidth)

	cv.Text(tr.repeatStart(), tr.Row, repeatGlyph(st.Repeat), modes.repeat, -1)
	markTransport(cv, tr, repeatGlyph(st.Repeat))

	if tr.Icons {
		drawModeIcons(cv, tr, st.Repeat, icons, modes.shuffle.FG, modes.repeat.FG)
	}

	if tr.Boxed {
		drawFrame(cv, tr.ButtonStart(), tr.ButtonEnd()-1, tr.Row, frame)
	}

	if st.Status == playback.StatusPlaying {
		cv.Text(tr.Center-glyphHalf, tr.Row, style.GlyphPauseLeft+" "+style.GlyphPauseRight, button, -1)

		return
	}

	cv.Text(tr.Center, tr.Row, style.GlyphPlay, button, 1)
}

// DrawEndVolume draws the volume ending just before column end, when it leaves a blank cell
// after the repeat glyph's slot or the repeat icon.
//
// The wheel turns the volume there. It drops the note glyph first when space runs out. The slot
// is as wide in every repeat mode, so the volume reads the same in all.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - tr: where the controls go.
//   - end: the column just right of the volume.
//   - st: the playback state, for the volume.
//   - pal: the styles to draw with.
func DrawEndVolume(cv *canvas.Canvas, tr Transport, end int, st *playback.State, pal *style.Palette) {
	if _, ok := st.NowPlaying(); !ok {
		return
	}

	label, paint := VolumeLabel(st, pal)
	width := drawRightOf(cv, tr.slotEnd(), end, tr.Row, []string{label, percentText(st.Volume)}, paint)

	cv.Mark(end-width, tr.Row, width, 1, VolumeZone{})
}

// DrawTimes draws the elapsed time left of the controls and the total time ending just before
// column end, each only when it leaves a blank cell beside the controls.
//
// A radio station shows the LIVE badge in the total time's place. While the track opens, the
// loading mark takes the elapsed time's place, in the accent. Where the text does not fit, the
// mark shows alone.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - tr: where the controls go.
//   - col: the first column of the elapsed time.
//   - end: the column just right of the total time.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func DrawTimes(cv *canvas.Canvas, tr Transport, col, end int, st *playback.State, pal *style.Palette) {
	if _, ok := st.NowPlaying(); !ok {
		return
	}

	if _, live := stations.Current(st); live {
		drawLiveTimes(cv, tr, col, end, st, pal)

		return
	}

	texts, paint := ElapsedTexts(st, pal, format.Clock(st.Position))
	if elapsed := style.FirstFit(texts, tr.ShuffleCol()-col); col+canvas.Width(elapsed) < tr.ShuffleCol() {
		cv.Text(col, tr.Row, elapsed, paint, -1)
	}

	drawRightOf(cv, tr.End(st.Repeat), end, tr.Row, []string{format.Clock(st.Duration)}, pal.Muted)
}

// drawRightOf draws the first of texts that, ending just before column end, starts after a
// blank cell right of column limit.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - limit: the column just right of what the text must not touch.
//   - end: the column just right of the text.
//   - row: the row to draw on.
//   - texts: the candidates, widest first.
//   - paint: the style of the text.
//
// Returns:
//   - int: the width of the text drawn, or 0 when none fits.
func drawRightOf(cv *canvas.Canvas, limit, end, row int, texts []string, paint canvas.Style) int {
	for _, text := range texts {
		start := end - canvas.Width(text)
		if start > limit {
			return cv.Text(start, row, text, paint, -1)
		}
	}

	return 0
}

// repeatGlyph returns the repeat glyph for a repeat mode.
//
// Parameters:
//   - mode: the repeat mode.
//
// Returns:
//   - string: the glyph, with a 1 after it for repeat one.
func repeatGlyph(mode queue.Repeat) string {
	if mode == queue.RepeatOne {
		return style.GlyphRepeatOne
	}

	return style.GlyphRepeat
}

// repeatOn reports whether a repeat mode repeats anything.
//
// Parameters:
//   - mode: the repeat mode.
//
// Returns:
//   - bool: true for repeat all and repeat one, and false for off and unknown modes.
func repeatOn(mode queue.Repeat) bool {
	switch mode {
	case queue.RepeatAll, queue.RepeatOne:
		return true
	case queue.RepeatOff:
		return false
	default:
		// Unknown modes draw like off.
		return false
	}
}

// VolumeLabel returns the volume as the players show it, "♪ 72%", and the style it shows in. While
// the output is muted it reads "× 72%" in text-dim, with the level the output returns to.
//
// Parameters:
//   - st: the playback state, for the volume and whether it is muted.
//   - pal: the styles to draw with.
//
// Returns:
//   - string: the glyph and the percentage.
//   - canvas.Style: the style.
func VolumeLabel(st *playback.State, pal *style.Palette) (string, canvas.Style) {
	if st.Muted {
		return style.GlyphMuted + " " + percentText(st.Volume), pal.Dim
	}

	return style.GlyphNote + " " + percentText(st.Volume), pal.Muted
}

// percentText formats the volume as a percentage, such as "72%".
//
// Parameters:
//   - volume: the volume from 0 to 1.
//
// Returns:
//   - string: the rounded percentage.
func percentText(volume float64) string {
	return fmt.Sprintf("%d%%", int(math.Round(volume*percent)))
}

// drawFrame draws a rounded box from column left to column right, on the rows above and below
// row, with its side bars on row.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - left: the column of the box's left side.
//   - right: the column of the box's right side.
//   - row: the row inside the box.
//   - paint: the style of the box.
func drawFrame(cv *canvas.Canvas, left, right, row int, paint canvas.Style) {
	rule := strings.Repeat(style.GlyphRule, right-left-1)

	cv.Text(left, row-1, style.CornerTopLeft+rule+style.CornerTopRight, paint, -1)
	cv.Text(left, row, style.EdgeVertical, paint, 1)
	cv.Text(right, row, style.EdgeVertical, paint, 1)
	cv.Text(left, row+1, style.CornerBottomLeft+rule+style.CornerBottomRight, paint, -1)
}

// ElapsedTexts returns the texts that show how far the current entry has played, longest first,
// with their style.
//
// While the entry opens, they are the loading mark in the accent. Otherwise they are the times,
// muted.
//
// Parameters:
//   - st: the playback state.
//   - pal: the styles to draw with.
//   - times: how far the entry has played, longest form first.
//
// Returns:
//   - []string: the texts to try in turn.
//   - canvas.Style: the style to draw them in.
func ElapsedTexts(st *playback.State, pal *style.Palette, times ...string) ([]string, canvas.Style) {
	if st.Loading {
		return []string{loadingText, loadingShort}, pal.Accent
	}

	return times, pal.Muted
}
