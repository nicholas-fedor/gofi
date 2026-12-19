// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"math"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/icon"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// Playing is what the players show beside the playback state: the marks and pictures the TUI
// keeps, and how the current item's source is named.
type Playing struct {
	// State is the playback state to show.
	State *playback.State
	// Icons are the pictures of the control icons, or nil to keep the glyphs.
	Icons *artwork.ControlIcons
	// Cover is the current track's cover, or nil while the placeholder shows.
	Cover *artwork.Tile
	// Source names the current item's source, with its status mark.
	Source SourceName
	// Mark is the favorite mark that follows the current item's title, or "" while it is no
	// favorite.
	Mark string
	// Cursor is the entry under the mini player's up next cursor.
	Cursor int
	// End is what the time at the end of the progress shows.
	End transport.EndTime
}

// SourceName is how the Now playing panel names the current item's source: its name, and its
// status mark in the status color.
type SourceName struct {
	// Name is the source's name, such as Navidrome.
	Name string
	// Mark is the status mark, such as a filled dot for a connected source.
	Mark string
	// Tone colors the mark.
	Tone theme.Token
}

// Divider labels.
const (
	// NowPlayingLabel names the player at the left of the divider.
	NowPlayingLabel = " Now playing "
	// nextLabel names the next track at the right of the divider.
	nextLabel = " Next "
)

// Star returns the favorite icon the player's star shows: the filled star while what plays is a
// favorite, as its mark says, and the outline otherwise.
//
// Returns:
//   - icon.Shape: [icon.Star] or [icon.StarOutline].
func (p *Playing) Star() icon.Shape {
	if p.Mark == "" {
		return icon.StarOutline
	}

	return icon.Star
}

// drawInfoLine draws "Title · Artist" centered in a span, dropping the artist first when
// space runs out. The title scrolls where it is cut.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the span.
//   - row: the row to draw on.
//   - width: the width of the span in cells.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawInfoLine(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *style.Palette) {
	item, ok := st.NowPlaying()
	if !ok {
		text := canvas.Fit(caption.IdleTitle, width)
		cv.Text(col+centered(width, canvas.Width(text)), row, text, pal.MutedBold, -1)

		return
	}

	title := cv.Scrolled(item.Title, width)
	artist := ""

	if rest := width - canvas.Width(title); item.Artist != "" && rest > canvas.Width(style.Separator) {
		artist = canvas.Fit(style.Separator+item.Artist, rest)
	}

	start := col + centered(width, canvas.Width(title)+canvas.Width(artist))
	written := cv.Text(start, row, title, pal.Title, -1)

	cv.Text(start+written, row, artist, pal.Muted, -1)
}

// DrawBlock draws the player of the wide layouts:
//   - the track info block at the left of area.
//   - the boxed controls tr places, with the volume after them.
//   - the progress row below the block, across area.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the info area. The block starts at its left column on its first row, and the
//     progress row spans its width on the row below the block.
//   - tr: where the controls go, on the block's middle row.
//   - playing: what the player shows: the state, the mark that follows the title, the control icons
//     and what the time at the end of the progress shows.
//   - pal: the styles to draw with.
//
// Returns:
//   - [layout.BlockRows]int: the first column right of the controls on each info row, past the
//     gutter, where a block beside them may start.
func DrawBlock(
	cv *canvas.Canvas, area *layout.Rect, tr transport.Transport, playing *Playing, pal *style.Palette,
) [layout.BlockRows]int {
	st := playing.State

	transport.Draw(cv, tr, st, playing.Star(), playing.Icons, pal)

	volumeEnd := tr.End(st)
	if _, ok := st.NowPlaying(); ok {
		col := tr.FollowCol(st)

		label, paint := transport.VolumeLabel(st, pal)

		volumeEnd = col + cv.Text(col, tr.Row, label, paint, -1)
		cv.MarkHover(col, tr.Row, volumeEnd-col, 1, transport.VolumeZone{})
	}

	drawInfoBlock(cv, area.Col, area.Row, infoEnds(tr), st, playing.Mark, pal)
	drawProgress(cv, area.Col, area.Row+layout.BlockRows, area.Width, st, playing.End, pal)

	gap := transport.Gutter

	return [layout.BlockRows]int{tr.ButtonEnd() + gap, volumeEnd + gap, tr.ButtonEnd() + gap}
}

// infoEnds returns where the rows of a block player's info block end. They keep a gutter of 2
// cells from the controls beside them. The title and album rows end at the play/pause button, and the artist
// row at the shuffle control.
//
// Parameters:
//   - tr: the controls beside the block.
//
// Returns:
//   - [layout.BlockRows]int: the first column right of the space for each row.
func infoEnds(tr transport.Transport) [layout.BlockRows]int {
	gap := transport.Gutter

	return [layout.BlockRows]int{tr.ButtonStart() - gap, tr.ShuffleCol() - gap, tr.ButtonStart() - gap}
}

// InsetBlock returns the info area and the boxed controls of a block player that keeps inset
// cells free at each side of the window, as the compact and mini layouts do.
//
// Parameters:
//   - width: the window width.
//   - row: the first info row.
//   - center: the column the play/pause button is centered on.
//
// Returns:
//   - layout.Rect: the info area, from the inset to the inset at the right.
//   - transport.Transport: the controls, on the block's middle row.
func InsetBlock(width, row, center int) (layout.Rect, transport.Transport) {
	inset := layout.PlayerInset(width)

	return layout.Rect{Col: inset, Row: row, Width: width - inset - inset, Height: layout.BlockRows + 1},
		transport.Transport{
			Center: center, Row: row + 1, Gap: transport.ModeGap, Edge: 0, Follows: transport.FollowsVolume,
			Boxed: true,
		}
}

// drawInfoBlock draws the title, artist and "Album · Year" rows from col, each cut to end
// before its column in ends. The title scrolls where it is cut. A marked title, or a marked
// station's name, is followed by its mark a space after it, in the accent. While nothing is
// current, the idle title takes the title's row and the idle hint the album's. Where the album's
// row is too short for the hint, it flows from the artist's row on to the album's.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the block.
//   - row: the title row.
//   - ends: the first column right of the space for each row.
//   - st: the playback state to show.
//   - mark: the mark that follows the title, or "" for none.
//   - pal: the styles to draw with.
func drawInfoBlock(
	cv *canvas.Canvas, col, row int, ends [layout.BlockRows]int, st *playback.State, mark string, pal *style.Palette,
) {
	item, ok := st.NowPlaying()
	if !ok {
		cv.Text(col, row, canvas.Fit(caption.IdleTitle, ends[0]-col), pal.MutedBold, -1)
		drawIdleHint(cv, col, row, ends, pal)

		return
	}

	raw, _ := st.CurrentItem()
	marked := -1

	if mark != "" {
		marked = 0
		if raw.Title != item.Title {
			// A station's name moves to the artist's row while its stream gives the title on air.
			marked = 1
		}
	}

	for i, line := range caption.TrackLines(&item, pal) {
		// The title, on the first row, scrolls where it is cut.
		fit := canvas.Fit
		if i == 0 {
			fit = cv.Scrolled
		}

		if i != marked {
			cv.Text(col, row+i, fit(line.Text, ends[i]-col), line.Style, -1)

			continue
		}

		written := cv.Text(col, row+i, fit(line.Text, ends[i]-col-layout.Margin), line.Style, -1)
		cv.Text(col+written+1, row+i, mark, pal.Accent, canvas.Width(mark))
	}
}

// drawIdleHint draws the idle hint on the album's row of an info block. Where that row is too
// short for it, the hint flows from the artist's row on to the album's. Those are the rooms a
// track's artist and album would take, which lets the hint read whole at the narrower players.
// Only what still does not fit is cut.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the block.
//   - row: the title row.
//   - ends: the first column right of the space for each row.
//   - pal: the styles to draw with.
func drawIdleHint(cv *canvas.Canvas, col, row int, ends [layout.BlockRows]int, pal *style.Palette) {
	last := layout.BlockRows - 1
	if canvas.Width(caption.IdleHint) <= ends[last]-col {
		cv.Text(col, row+last, caption.IdleHint, pal.Dim, -1)

		return
	}

	words := strings.Fields(caption.IdleHint)
	first, room := 0, ends[1]-col

	for first < len(words) && canvas.Width(strings.Join(words[:first+1], " ")) <= room {
		first++
	}

	cv.Text(col, row+1, strings.Join(words[:first], " "), pal.Dim, -1)
	cv.Text(col, row+last, canvas.Fit(strings.Join(words[first:], " "), ends[last]-col), pal.Dim, -1)
}

// DrawNextBlock draws the rows of the next track from row down, right-aligned to end. They mirror
// the info block. Each row starts no further left than its column in starts. Each row's text
// opens the Queue view.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - starts: the leftmost column each row may use.
//   - end: the first column right of the block.
//   - row: the first row.
//   - lines: the rows to draw, at most [layout.BlockRows] of them.
func DrawNextBlock(cv *canvas.Canvas, starts [layout.BlockRows]int, end, row int, lines []style.Segment) {
	for i, line := range lines {
		text := canvas.Fit(line.Text, end-starts[i])
		width := canvas.Width(text)

		cv.Text(end-width, row+i, text, line.Style, -1)
		cv.MarkHover(end-width, row+i, width, 1, QueueViewZone{})
	}
}

// drawProgress draws "elapsed ━━━●─── total" across a span. Without a current track it draws
// the empty bar alone. A radio station has no length, so it draws the live row instead. The
// bar of a track with a length seeks when clicked or dragged, and a click on the time at its end
// turns that time between the length and the time left. While the track opens, the loading mark
// takes the elapsed time's place, in the accent.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row to draw on.
//   - width: the width of the span in cells.
//   - st: the playback state to show.
//   - shown: what the time at the end shows.
//   - pal: the styles to draw with.
func drawProgress(
	cv *canvas.Canvas, col, row, width int, st *playback.State, shown transport.EndTime, pal *style.Palette,
) {
	if _, live := stations.Current(st); live {
		drawLiveRow(cv, col, row, width, st, pal)

		return
	}

	// The bar sits between the times, with a blank cell on each side. It keeps at least one cell.
	right := transport.EndText(st, shown)
	texts, paint := transport.ElapsedTexts(st, pal, format.Clock(st.Position))
	left := style.FirstFit(texts, width-canvas.Width(right)-1-1)
	start, end := col+canvas.Width(left)+1, col+width-canvas.Width(right)-1

	length := end - start
	if length <= 0 {
		return
	}

	if _, ok := st.NowPlaying(); !ok {
		cv.Text(start, row, strings.Repeat(style.GlyphTrack, length), pal.Track, -1)

		return
	}

	if st.Duration > 0 {
		cv.Mark(start, row, length, 1, SeekZone{})
		cv.MarkHover(end+1, row, canvas.Width(right), 1, transport.EndZone{})
	}

	cv.Text(col, row, left, paint, -1)
	cv.Text(end+1, row, right, pal.Muted, -1)

	knob := 0

	if st.Duration > 0 {
		frac := min(max(float64(st.Position)/float64(st.Duration), 0), 1)

		knob = min(int(math.Round(frac*float64(length))), length-1)
	}

	cv.Text(start, row, strings.Repeat(style.GlyphFill, knob), pal.Fill, -1)
	cv.Text(start+knob, row, style.GlyphKnob, pal.Text, 1)
	cv.Text(start+knob+1, row, strings.Repeat(style.GlyphTrack, length-knob-1), pal.Track, -1)
}

// centered returns how far into a span a text starts when centered, with any odd cell on the
// left.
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

// DrawDivider draws the rule above the player, labeled "Now playing" when the window is wide.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the row of the rule.
//   - pal: the styles to draw with.
func DrawDivider(cv *canvas.Canvas, row int, pal *style.Palette) {
	width := cv.Width()

	style.DrawRule(cv, 0, row, width, pal.Border)

	if width >= layout.LabelMinWidth {
		cv.Text(layout.Margin, row, NowPlayingLabel, pal.MutedBold, -1)
	}
}

// DrawNextLabel labels the divider "Next" at the right, mirroring "Now playing" at the left. The
// label opens the Queue view, as the next track below it does.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the row of the divider.
//   - pal: the styles to draw with.
func DrawNextLabel(cv *canvas.Canvas, row int, pal *style.Palette) {
	col := cv.Width() - layout.Margin - canvas.Width(nextLabel)

	cv.Text(col, row, nextLabel, pal.MutedBold, -1)
	cv.MarkHover(col, row, canvas.Width(nextLabel), 1, QueueViewZone{})
}
