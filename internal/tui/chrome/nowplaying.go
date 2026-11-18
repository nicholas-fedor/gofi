// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// Playing is what the players show beside the playback state: the marks and pictures the TUI
// keeps, and how the current item's source is named.
type Playing struct {
	// State is the playback state to show.
	State *playback.State
	// Icons are the pictures of the mode icons, or nil to keep the glyphs.
	Icons *artwork.ModeIcons
	// Cover is the current track's cover, or nil while the placeholder shows.
	Cover *artwork.Tile
	// Source names the current item's source, with its status mark.
	Source SourceName
	// Mark follows the current item's title, such as the favorite mark, or is "".
	Mark string
	// Cursor is the entry under the mini player's up next cursor.
	Cursor int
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

// Now playing panel geometry, from the full layout boards and the player bar states.
const (
	// artCol is the first column of the cover art.
	artCol = 2
	// artWidth is the width of the cover art in cells.
	artWidth = 8
	// artRows is the height of the cover art: the info block and the progress row.
	artRows = layout.BlockRows + 1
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

// PlayerTile returns the size of the cover art the Now playing panel shows, which the covers load
// at: 8 cells wide and 4 rows high.
//
// Returns:
//   - artwork.TileSize: the size.
func PlayerTile() artwork.TileSize {
	return artwork.TileSize{Cols: artWidth, Rows: artRows}
}

// drawNowPlaying draws the Now playing panel of the full layout at the bottom of the window:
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
//   - playing: what the panel shows.
//   - pal: the styles to draw with.
func drawNowPlaying(cv *canvas.Canvas, playing *Playing, pal *style.Palette) {
	width, row := cv.Width(), cv.Height()-layout.NowPlayingRows
	surface := style.On(pal.Theme, theme.Surface)
	st := playing.State

	box := layout.Rect{Col: 0, Row: row, Width: width, Height: layout.NowPlayingRows}
	style.DrawRoundBox(cv, &box, surface.Border, surface.Base)
	cv.Text(layout.Margin, row, player.NowPlayingLabel, surface.MutedBold, -1)
	drawArt(cv, row+1, st, playing.Cover, pal)

	end := width - nowPlayingEndInset
	area := layout.Rect{Col: nowPlayingInfoCol, Row: row + 1, Width: end - nowPlayingInfoCol, Height: artRows}
	tr := transport.Transport{
		Center: width/layout.Halves - 1, Row: area.Row + 1, Gap: transport.WideModeGap, Boxed: true, Icons: true,
	}
	free := player.DrawBlock(cv, &area, tr, st, playing.Mark, playing.Icons, &surface)

	cv.Mark(artCol, row+1, artWidth, artRows, player.NowViewZone{})
	player.MarkInfoBlock(cv, area.Col, area.Row, tr)

	if next, ok := st.Next(); ok {
		lines := caption.TrackLines(&next, &surface)

		player.DrawNextLabel(cv, row, &surface)
		player.DrawNextBlock(cv, free, end, row+1, lines[:layout.BlockRows-1])
	} else {
		player.DrawLiveDescription(cv, free[1], end, row+1+1, st, &surface)
	}

	drawSourceLine(cv, free[layout.BlockRows-1], end, row+layout.BlockRows, playing, &surface)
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
// for the format. Nothing shows without a current track or the room for the mark and a cell of
// the name.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - start: the leftmost column the line may use.
//   - end: the column just right of the line.
//   - row: the row to draw on.
//   - playing: the playback state and how the current item's source is named.
//   - pal: the styles on the panel's surface.
func drawSourceLine(cv *canvas.Canvas, start, end, row int, playing *Playing, pal *style.Palette) {
	_, ok := playing.State.NowPlaying()
	room := end - start - 1 - sourceMarkGap

	if !ok || room <= 0 {
		return
	}

	name := playing.Source.Name

	end = drawFormat(cv, start+1+sourceMarkGap+canvas.Width(name), end, row, playing.State, pal)

	text := canvas.Fit(name, end-start-1-sourceMarkGap)
	col := end - canvas.Width(text)

	cv.Text(col, row, text, pal.Dim, -1)
	cv.Text(col-sourceMarkGap-1, row, playing.Source.Mark, pal.Style(playing.Source.Tone, theme.Surface, false), 1)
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
	if !ok || stations.IsStation(&item) || st.Stream != (audio.Live{}) {
		return ""
	}

	encoding := item.Format

	encoding.Bitrate = 0

	return caption.Encoding(encoding)
}
