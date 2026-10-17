// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// nowViewSources is what the Now playing view's details read beside the current track: the
// sources that name its source, the audio output, and the scrobbler's latest report.
type nowViewSources struct {
	// scrobble is the scrobbler's latest report, which the Scrobble row shows.
	scrobble *scrobble.Report
	// lineup lists the sources as the sidebar lists them.
	lineup []menuEntry
	// output is what the audio output plays through, or the zero device when it is not known.
	output audio.Device
}

// nowViewTitle names the Now playing view in its panel's top border and in the header
// breadcrumb, from the 120x36 design board.
const nowViewTitle = "Now playing"

// Now playing view geometry, from the 120x36 design board. Offsets count from the inside of the
// panel's border.
const (
	// nowViewArtCol is how far the cover art starts right of the inside of the left border.
	nowViewArtCol = 2
	// nowViewArtRow is how far the cover art starts below the inside of the top border.
	nowViewArtRow = 1
	// nowViewArtWidth is the width of the cover art in cells, one half-block pixel each.
	nowViewArtWidth = 32
	// nowViewArtHeight is the height of the cover art in cells, two half-block pixels each, so
	// the art is square.
	nowViewArtHeight = 16
	// nowViewInfoCol is where the track info, the details and the up next list start, past the
	// art and four blank cells.
	nowViewInfoCol = 38
	// nowViewInfoRow is the row of the title.
	nowViewInfoRow = 2
	// nowViewDetailRow is the row of the first detail, past a blank row below the info.
	nowViewDetailRow = 6
	// nowViewValueCol is how far a detail's value starts right of its label.
	nowViewValueCol = 12
	// nowViewUpNextRow is the row of the up next header.
	nowViewUpNextRow = 13
	// nowViewUpNextMax is the most entries the up next list shows.
	nowViewUpNextMax = 6
	// nowViewUpNextTitleCol is how far the up next titles start right of their numbers.
	nowViewUpNextTitleCol = 3
	// nowViewEndInset is how far the text ends from the inside of the right border.
	nowViewEndInset = 1
)

// drawNowPlayingView draws the Now playing view in the main panel's place: the current track's
// cover over the cover art placeholder, its title, artist and album with where it sits on the
// album, its format, ReplayGain, source and the audio output, how the scrobbler stands with it,
// and the entries that play next. Nothing draws past the inside of the panel's border.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state to show.
//   - from: the sources as the sidebar lists them, which name the current track's source, the
//     audio output, and the scrobbler's latest report.
//   - cover: the current track's cover, or nil while the placeholder shows.
//   - pal: the styles to draw with.
func drawNowPlayingView(
	cv *canvas.Canvas, area *layout.Rect, st *playback.State, from *nowViewSources, cover *artwork.Tile,
	pal *style.Palette,
) {
	inside := style.DrawPanel(cv, area, &style.Panel{
		Title: nowViewTitle, Count: "", Footer: "", Toolbar: nil, Menus: nil, Background: theme.Background,
		CountCells: 0, Dashes: 0, Focused: true,
	}, pal)

	drawNowViewArt(cv, &inside, st, cover, pal)
	drawNowViewInfo(cv, &inside, st, from, pal)
	drawNowViewUpNext(cv, &inside, st.UpNext(), pal)
}

// drawNowViewArt fills the cover art placeholder and draws the current track's cover over it once
// it has loaded, cut to the inside of the panel. Without a current track the placeholder shows
// the note glyph in its middle, as the player's art does.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - st: the playback state.
//   - cover: the current track's cover, or nil while the placeholder shows.
//   - pal: the styles to draw with.
func drawNowViewArt(
	cv *canvas.Canvas, inside *layout.Rect, st *playback.State, cover *artwork.Tile, pal *style.Palette,
) {
	col, row := inside.Col+nowViewArtCol, inside.Row+nowViewArtRow
	width := min(nowViewArtWidth, inside.Width-nowViewArtCol)
	height := min(nowViewArtHeight, inside.Height-nowViewArtRow)

	if width <= 0 || height <= 0 {
		return
	}

	cv.Fill(col, row, width, height, pal.Art)
	artwork.DrawTile(cv, &layout.Rect{Col: col, Row: row, Width: width, Height: height}, cover)

	if _, ok := st.NowPlaying(); !ok {
		note := pal.Style(theme.TextDim, theme.ArtPlaceholder, false)

		cv.Text(col+(width-1)/layout.Halves, row+(height-1)/layout.Halves, style.GlyphNote, note, 1)
	}
}

// drawNowViewInfo draws the current track's title in bold, its artist in the accent and its
// album, year and place on the album muted, then its details, with the Scrobble row below
// them. Without a current track it says that nothing is playing, as the player does.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - st: the playback state.
//   - from: the sources, the audio output and the scrobbler's report the details name.
//   - pal: the styles to draw with.
func drawNowViewInfo(
	cv *canvas.Canvas, inside *layout.Rect, st *playback.State, from *nowViewSources, pal *style.Palette,
) {
	row := inside.Row + nowViewInfoRow

	item, ok := st.NowPlaying()
	if !ok {
		nowViewText(cv, inside, row, player.IdleTitle, pal.MutedBold)
		nowViewText(cv, inside, row+player.BlockRows-1, player.IdleHint, pal.Dim)

		return
	}

	lines := player.TrackLines(&item, pal)

	// The artist and the album stand out more here than in the player, and the album line says
	// where the track sits on the album, which the player leaves out.
	lines[1].Style, lines[2].Style = pal.Accent, pal.Muted
	lines[2].Text = joinDetails(lines[2].Text, trackPlace(&item))

	for i, line := range lines {
		nowViewText(cv, inside, row+i, line.Text, line.Style)
	}

	details := nowViewDetails(&item, st.Gain, from)

	drawNowViewDetails(cv, inside, details, pal)
	drawNowViewScrobble(cv, inside, inside.Row+nowViewDetailRow+len(details), scrobbleMarks(from.scrobble, st), pal)
}

// drawNowViewUpNext draws the up next header and at most nowViewUpNextMax entries below it, as
// far as the panel reaches: each entry's number, its title, bold for the entry that plays next,
// and its length at the right. A double-click on an entry plays it. An empty list draws nothing.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - next: the entries that play next.
//   - pal: the styles to draw with.
func drawNowViewUpNext(cv *canvas.Canvas, inside *layout.Rect, next []playback.Entry, pal *style.Palette) {
	if len(next) == 0 {
		return
	}

	header := inside.Row + nowViewUpNextRow
	col, end := inside.Col+nowViewInfoCol, inside.Col+inside.Width-nowViewEndInset

	nowViewText(cv, inside, header, player.UpNextHeader, pal.DimBold)

	for i := range min(len(next), nowViewUpNextMax, inside.Row+inside.Height-header-1) {
		item, row := &next[i].Item, header+1+i
		length := player.EntryLength(item)
		lengthCol := end - canvas.Width(length)
		titleCol := col + nowViewUpNextTitleCol

		title := pal.Muted
		if i == 0 {
			title = pal.Title
		}

		nowViewTextAt(cv, inside, col, row, canvas.Fit(strconv.Itoa(i+1), titleCol-col), pal.Dim)
		nowViewTextAt(cv, inside, titleCol, row, canvas.Fit(item.Title, lengthCol-layout.Margin-titleCol), title)
		nowViewTextAt(cv, inside, lengthCol, row, length, pal.Dim)

		if end > col {
			cv.Mark(col, row, end-col, 1, upNextEntryZone{id: next[i].ID})
		}
	}
}

// nowViewText writes text from the info column on a row of the panel, cut before the text's end.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - row: the canvas row.
//   - text: the text to write.
//   - paint: the style of the text.
func nowViewText(cv *canvas.Canvas, inside *layout.Rect, row int, text string, paint canvas.Style) {
	nowViewTextAt(cv, inside, inside.Col+nowViewInfoCol, row, text, paint)
}

// nowViewTextAt writes text from col on a row of the panel, cut before the text's end. Text that
// would start left of the inside of the panel or below it gets nothing.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - col: the first column.
//   - row: the canvas row.
//   - text: the text to write.
//   - paint: the style of the text.
func nowViewTextAt(cv *canvas.Canvas, inside *layout.Rect, col, row int, text string, paint canvas.Style) {
	if col < inside.Col || row >= inside.Row+inside.Height {
		return
	}

	cv.Text(col, row, canvas.Fit(text, inside.Col+inside.Width-nowViewEndInset-col), paint, -1)
}
