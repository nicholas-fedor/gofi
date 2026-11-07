// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Now playing panel geometry, from the full layout boards and the player bar states.
const (
	// artCol is the first column of the cover art.
	artCol = 2
	// artWidth is the width of the cover art in cells.
	artWidth = 8
	// artRows is the height of the cover art: the info block and the progress row.
	artRows = player.BlockRows + 1
	// nowPlayingInfoCol is the first column of the info block and the progress row, past the art.
	nowPlayingInfoCol = 12
	// nowPlayingEndInset is how far the next track and the progress row end from the right edge
	// of the window: the border and two blank cells.
	nowPlayingEndInset = 3
	// sourceMarkGap is the space between the source's status mark and its name.
	sourceMarkGap = 1
	// formatGap is the space between the source's name and the track's format after it, as the
	// 200x50 board shows them.
	formatGap = 2
)

// drawNowPlaying draws the Now playing panel of the full layout from row down:
//   - the cover art.
//   - the info block.
//   - the controls with the volume.
//   - the next track mirrored on the right, with the current track's source below it.
//   - the progress row across the info area.
//
// The panel's top border is the divider, labeled Now playing on the left and Next on the right. A
// radio station with no entry after it shows its description where the next track would be. It
// shows the live row with the stream's format in place of the progress row. The art and the info
// block open the Now playing view, and the next track opens the Queue view.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the top border's row.
//   - st: the playback state to show.
//   - vw: the TUI state, which holds the sources and their status.
//   - pal: the styles to draw with.
func drawNowPlaying(cv *canvas.Canvas, row int, st *playback.State, vw *view, pal *style.Palette) {
	width := cv.Width()
	surface := style.On(pal.Theme, theme.Surface)

	box := layout.Rect{Col: 0, Row: row, Width: width, Height: nowPlayingRows}
	style.DrawRoundBox(cv, &box, surface.Border, surface.Base)
	cv.Text(layout.Margin, row, player.NowPlayingLabel, surface.MutedBold, -1)
	drawArt(cv, row+1, st, vw.artwork.Playing(st, playerTile(), pal.Theme.Color(theme.Surface)), pal)

	end := width - nowPlayingEndInset
	area := layout.Rect{Col: nowPlayingInfoCol, Row: row + 1, Width: end - nowPlayingInfoCol, Height: artRows}
	tr := player.Transport{
		Center: width/layout.Halves - 1, Row: area.Row + 1, Gap: player.WideModeGap, Boxed: true, Icons: true,
	}
	zones := chrome.PlayerZones()
	free := player.DrawBlock(cv, &area, tr, st, vw.marks.Playing(st), vw.artwork.Icons(), zones, &surface)

	cv.Mark(artCol, row+1, artWidth, artRows, zones.NowView)
	player.MarkInfoBlock(cv, area.Col, area.Row, tr, zones)

	if next, ok := st.Next(); ok {
		lines := player.TrackLines(&next, &surface)

		player.DrawNextLabel(cv, row, zones, &surface)
		player.DrawNextBlock(cv, free, end, row+1, lines[:player.BlockRows-1], zones)
	} else {
		player.DrawLiveDescription(cv, free[1], end, row+1+1, st, &surface)
	}

	drawSourceLine(cv, free[player.BlockRows-1], end, row+player.BlockRows, st, vw, &surface)
}

// drawArt draws the current track's cover over the cover art placeholder once it has loaded.
// Without a current track the placeholder shows the note glyph in its middle.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the first row of the art.
//   - st: the playback state.
//   - cover: the current track's cover, or nil while the placeholder shows.
//   - pal: the styles to draw with.
func drawArt(cv *canvas.Canvas, row int, st *playback.State, cover *artwork.Tile, pal *style.Palette) {
	cv.Fill(artCol, row, artWidth, artRows, pal.Art)
	artwork.DrawTile(cv, &layout.Rect{Col: artCol, Row: row, Width: artWidth, Height: artRows}, cover)

	if _, ok := st.NowPlaying(); !ok {
		note := pal.Style(theme.TextDim, theme.ArtPlaceholder, false)

		cv.Text(artCol+(artWidth-1)/layout.Halves, row+(artRows-1)/layout.Halves, style.GlyphNote, note, 1)
	}
}

// drawSourceLine draws the current track's source right-aligned to end: its status mark in the
// status color and its name. The track's format follows it where the window and the row have room
// for the format. A source the sidebar does not list shows its kind, with the connected mark for
// internet radio and the unchecked mark for any other source. Nothing shows without a current
// track or the room for the mark and a cell of the name.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - start: the leftmost column the line may use.
//   - end: the column just right of the line.
//   - row: the row to draw on.
//   - st: the playback state.
//   - vw: the TUI state, which holds the sources and their status.
//   - pal: the styles on the panel's surface.
func drawSourceLine(cv *canvas.Canvas, start, end, row int, st *playback.State, vw *view, pal *style.Palette) {
	item, ok := st.NowPlaying()
	room := end - start - 1 - sourceMarkGap

	if !ok || room <= 0 {
		return
	}

	name, status := accounts.SourceLabel(item.Source), unlistedStatus(item.Source)

	for i := range vw.lineup {
		if vw.lineup[i].Key == item.Source {
			name, status = vw.lineup[i].Name, vw.lineup[i].Status

			break
		}
	}

	end = drawFormat(cv, start+1+sourceMarkGap+canvas.Width(name), end, row, st, pal)

	look := sourcecard.Listed(status)
	text := canvas.Fit(name, end-start-1-sourceMarkGap)
	col := end - canvas.Width(text)

	cv.Text(col, row, text, pal.Dim, -1)
	cv.Text(col-sourceMarkGap-1, row, look.Mark, pal.Style(look.Tone, theme.Surface, false), 1)
}

// drawFormat draws the current track's format right-aligned to end and dim: its codec, bit depth
// and sample rate, without the bitrate. A live stream has none. It draws in a window wide enough
// for the Up next panel, as the 200x50 board shows it after the source. Narrower windows leave it
// out, as the 120x36 board does. It shows only when the source's line still fits whole left of it,
// so a short row drops the format first.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - least: the column the source's line needs to end at or past.
//   - end: the column just right of the format.
//   - row: the row to draw on.
//   - st: the playback state.
//   - pal: the styles on the panel's surface.
//
// Returns:
//   - int: the column just right of the room left for the source's line, or end when the
//     format does not show.
func drawFormat(cv *canvas.Canvas, least, end, row int, st *playback.State, pal *style.Palette) int {
	encoding := trackFormat(st)
	col := end - canvas.Width(encoding)

	if encoding == "" || cv.Width() < layout.UpNextMinWidth || col-formatGap < least {
		return end
	}

	cv.Text(col, row, encoding, pal.Dim, -1)

	return col - formatGap
}

// trackFormat returns the format the Now playing panel names after the current track's source:
// its codec, bit depth and sample rate, without the bitrate, as the 200x50 board shows them. A
// radio station or another live stream gets none, because the live player names the stream's
// format itself.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - string: the format, or "" without a current track, for a live stream, or when nothing is
//     known.
func trackFormat(st *playback.State) string {
	item, ok := st.NowPlaying()
	if !ok || stations.IsStation(&item) || st.Stream != (media.Live{}) {
		return ""
	}

	encoding := item.Format

	encoding.Bitrate = 0

	return caption.Encoding(encoding)
}
