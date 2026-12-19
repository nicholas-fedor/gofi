// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"fmt"
	"math"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/icon"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Transport places the transport controls on one row, mirrored around the play/pause button:
// shuffle, previous, play/pause, next and repeat, and then the favorite star. Shuffle, repeat and
// the star are icons two cells wide, each 2 cells from the control before or after it. They are
// images where the terminal draws them, and their glyphs otherwise. The star gives way on a row
// too narrow for it and what follows it, so the volume, the length or the LIVE badge keeps its
// place.
type Transport struct {
	// Center is the column the play/pause glyph is centered on.
	Center int
	// Row is the row of the controls.
	Row int
	// Gap is the empty cells between the favorite star and what follows it on the row, such as the
	// volume.
	Gap int
	// Edge is the first column right of what follows the controls, or 0 on a row with room for
	// the whole of it, such as the block players'.
	Edge int
	// Follows is what follows the controls on the row.
	Follows Follower
	// Boxed draws the play/pause button in a bordered box that also takes the rows above and
	// below Row.
	Boxed bool
}

// Follower is what follows the controls on their row, which the favorite star gives way to.
type Follower int

// What follows the controls.
const (
	// FollowsVolume is the volume.
	FollowsVolume Follower = iota + 1
	// FollowsTimes is the length of what plays, or the LIVE badge of a station.
	FollowsTimes
)

// Transport geometry, from the design's controls row.
const (
	// glyphHalf is how far the plain play/pause glyph reaches either side of its center.
	glyphHalf = 1
	// boxHalf is how many cells the bordered box extends either side of its center.
	boxHalf = 3
	// skipGap is the empty cells between the play/pause button and each skip control.
	skipGap = 2
	// skipWidth is the width of a skip control: its bar and its arrow.
	skipWidth = 2
	// ModeGap is the gap of the compact and mini players: the empty cells between the favorite star
	// and the volume that follows it.
	ModeGap = 3
	// WideModeGap is the gap of the full layout's player, which keeps the volume further out.
	WideModeGap = 6
	// Gutter is the empty cells kept between track text and the controls beside it.
	Gutter = 2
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

// ButtonEnd returns the first column right of the play/pause button.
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

// End returns the first column right of the controls: of the favorite star, or of the repeat icon
// where the star gives way. The repeat icon is as wide as the widest repeat glyph, so nothing
// drawn after the controls moves with the repeat mode.
//
// Parameters:
//   - st: the playback state, for what follows the controls.
//
// Returns:
//   - int: the column after the controls.
func (tr Transport) End(st *playback.State) int {
	if tr.starShown(st) {
		return tr.starStart() + artwork.ControlIconWidth
	}

	return tr.repeatStart() + artwork.ControlIconWidth
}

// FollowCol returns the first column of what follows the controls on their row, such as the
// volume: gap cells after the controls.
//
// Parameters:
//   - st: the playback state, for what follows the controls.
//
// Returns:
//   - int: the column.
func (tr Transport) FollowCol(st *playback.State) int {
	return tr.End(st) + tr.Gap
}

// followWidth returns the width of the narrowest text that follows the controls, at its widest:
// the volume at 100%, the time left of what plays, or the short LIVE badge of a station. The
// width is the same while the volume turns and the end time flips between the length and the time
// left. Whether the star shows depends on that width, and does not change with them.
//
// Parameters:
//   - st: the playback state, for the length and whether a station plays.
//
// Returns:
//   - int: the width in cells.
func (tr Transport) followWidth(st *playback.State) int {
	switch tr.Follows {
	case FollowsTimes:
		if _, live := stations.Current(st); live {
			return canvas.Width(liveBadgeShort)
		}

		return canvas.Width(EndText(st, EndLeft))
	default:
		return canvas.Width(percentText(1))
	}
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

// starShown reports whether the favorite star shows: on a row with room for all that follows it,
// and otherwise while the narrowest text that follows the controls still fits after it with a
// blank cell between.
//
// Parameters:
//   - st: the playback state, for what follows the controls.
//
// Returns:
//   - bool: whether the star shows.
func (tr Transport) starShown(st *playback.State) bool {
	if tr.Edge == 0 {
		return true
	}

	return tr.Edge-tr.followWidth(st) > tr.starStart()+artwork.ControlIconWidth
}

// Draw draws the controls tr places, each of which a click works.
//
// Without a current track the skip controls are dim and the button is muted. A radio station dims
// the previous control, since a live stream cannot go back. It dims the next control too while no
// entry follows it. Shuffle and repeat take the accent while they are on, and the star while what
// plays is a favorite. Their pictures cover their glyphs when the screen draws pictures.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - tr: where the controls go.
//   - st: the playback state, for the status, shuffle and repeat.
//   - star: the favorite icon, [icon.Star] while what plays is a favorite.
//   - icons: the pictures of the control icons, or nil to keep the glyphs.
//   - pal: the styles to draw with.
func Draw(
	cv *canvas.Canvas, tr Transport, st *playback.State, star icon.Shape, icons *artwork.ControlIcons,
	pal *style.Palette,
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

	styles := controlStyles(st, star, pal)

	cv.Text(tr.ShuffleCol(), tr.Row, style.GlyphShuffle, styles.shuffle, 1)
	cv.Text(tr.prevCol(), tr.Row, style.GlyphPrevBar+style.GlyphPrev, prev, skipWidth)
	cv.Text(tr.nextCol(), tr.Row, style.GlyphNext+style.GlyphNextBar, next, skipWidth)

	cv.Text(tr.repeatStart(), tr.Row, repeatGlyph(st.Repeat), styles.repeat, -1)
	markTransport(cv, tr)

	if tr.starShown(st) {
		cv.Text(tr.starStart(), tr.Row, starGlyph(star), styles.star, 1)
		cv.MarkHover(tr.starStart(), tr.Row, artwork.ControlIconWidth, 1, FavoriteZone{})
	}

	drawControlIcons(cv, tr.Row, tr.controlIcons(st, star, styles), icons)

	if tr.Boxed {
		drawFrame(cv, tr.ButtonStart(), tr.ButtonEnd()-1, tr.Row, frame)
	}

	if st.Status == playback.StatusPlaying {
		cv.Text(tr.Center-glyphHalf, tr.Row, style.GlyphPauseLeft+" "+style.GlyphPauseRight, button, -1)

		return
	}

	cv.Text(tr.Center, tr.Row, style.GlyphPlay, button, 1)
}

// DrawEndVolume draws the volume ending right before the row's edge, when it leaves a blank cell
// after the controls.
//
// The wheel turns the volume there. It drops the note glyph first when space runs out. The repeat
// icon is as wide in every repeat mode, and the volume is drawn the same in each.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - tr: where the controls go, with the row's edge.
//   - st: the playback state, for the volume.
//   - pal: the styles to draw with.
func DrawEndVolume(cv *canvas.Canvas, tr Transport, st *playback.State, pal *style.Palette) {
	if _, ok := st.NowPlaying(); !ok {
		return
	}

	label, paint := VolumeLabel(st, pal)
	width := drawRightOf(cv, tr.End(st), tr.Edge, tr.Row, []string{label, percentText(st.Volume)}, paint)

	cv.MarkHover(tr.Edge-width, tr.Row, width, 1, VolumeZone{})
}

// drawRightOf draws the first of the candidate texts that fits. A text fits when, ending right
// before the end column, it starts after a blank cell right of the limit column.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - limit: the first column right of what the text must not touch.
//   - end: the first column right of the text.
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

// starGlyph returns the glyph of the favorite star, which is drawn in place of its picture.
//
// Parameters:
//   - star: the favorite icon.
//
// Returns:
//   - string: the filled star for [icon.Star], and its outline otherwise.
func starGlyph(star icon.Shape) string {
	if star == icon.Star {
		return style.GlyphStar
	}

	return style.GlyphStarOutline
}

// repeatOn reports whether a repeat mode turns repeat on.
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
