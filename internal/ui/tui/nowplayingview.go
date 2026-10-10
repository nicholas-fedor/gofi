// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// nowViewDetail is one row of the Now playing view's details: a label and its value.
type nowViewDetail struct {
	// label names the detail, such as Format.
	label string
	// value is what the detail says.
	value string
}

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

// Now playing view copy, from the 120x36 design board.
const (
	// nowViewTitle names the view in its panel's top border and in the header breadcrumb.
	nowViewTitle = "Now playing"
	// nowViewFormatLabel names the format detail.
	nowViewFormatLabel = "Format"
	// nowViewSourceLabel names the source detail.
	nowViewSourceLabel = "Source"
	// nowViewOutputLabel names the audio output detail.
	nowViewOutputLabel = "Output"
)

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
// album, its format, source and the audio output, how the scrobbler stands with it, and the
// entries that play next. Nothing draws past the inside of the panel's border.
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
	cv *canvas.Canvas, area *rect, st *playback.State, from *nowViewSources, cover artTile, pal *palette,
) {
	inside := drawPanel(cv, area, &panelSpec{
		title: nowViewTitle, count: "", footer: "", toolbar: nil, menus: nil, background: theme.Background,
		countCells: 0, dashes: 0, focused: true,
	}, pal)

	drawNowViewArt(cv, &inside, st, cover, pal)
	drawNowViewInfo(cv, &inside, st, from, pal)
	drawNowViewUpNext(cv, &inside, upNext(st), pal)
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
func drawNowViewArt(cv *canvas.Canvas, inside *rect, st *playback.State, cover artTile, pal *palette) {
	col, row := inside.col+nowViewArtCol, inside.row+nowViewArtRow
	width := min(nowViewArtWidth, inside.width-nowViewArtCol)
	height := min(nowViewArtHeight, inside.height-nowViewArtRow)

	if width <= 0 || height <= 0 {
		return
	}

	cv.Fill(col, row, width, height, pal.art)
	drawArtTile(cv, &rect{col: col, row: row, width: width, height: height}, cover)

	if _, ok := current(st); !ok {
		note := pal.style(theme.TextDim, theme.ArtPlaceholder, false)

		cv.Text(col+(width-1)/halves, row+(height-1)/halves, glyphNote, note, 1)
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
func drawNowViewInfo(cv *canvas.Canvas, inside *rect, st *playback.State, from *nowViewSources, pal *palette) {
	row := inside.row + nowViewInfoRow

	item, ok := current(st)
	if !ok {
		nowViewText(cv, inside, row, idleTitle, pal.mutedBold)
		nowViewText(cv, inside, row+blockRows-1, idleHint, pal.dim)

		return
	}

	lines := trackLines(&item, pal)

	// The artist and the album stand out more here than in the player, and the album line says
	// where the track sits on the album, which the player leaves out.
	lines[1].style, lines[2].style = pal.accent, pal.muted
	lines[2].text = joinDetails(lines[2].text, trackPlace(&item))

	for i, line := range lines {
		nowViewText(cv, inside, row+i, line.text, line.style)
	}

	details := nowViewDetails(&item, from)

	drawNowViewDetails(cv, inside, details, pal)
	drawNowViewScrobble(cv, inside, inside.row+nowViewDetailRow+len(details), scrobbleMarks(from.scrobble, st), pal)
}

// nowViewDetails returns the details the Now playing view lists for a track: its format when
// the source reports any of it, its source, and the audio output once it is known. A detail
// with nothing to say takes no row, so the ones below it move up.
//
// Parameters:
//   - item: the current track.
//   - from: the sources and the audio output.
//
// Returns:
//   - []nowViewDetail: the details, in display order.
func nowViewDetails(item *playback.Item, from *nowViewSources) []nowViewDetail {
	var details []nowViewDetail

	if format := formatText(item.Format); format != "" {
		details = append(details, nowViewDetail{label: nowViewFormatLabel, value: format})
	}

	details = append(details, nowViewDetail{label: nowViewSourceLabel, value: nowViewSource(from.lineup, item.Source)})

	if output := outputText(from.output); output != "" {
		details = append(details, nowViewDetail{label: nowViewOutputLabel, value: output})
	}

	return details
}

// drawNowViewDetails draws the details from the first detail row down, each label dim and its
// value muted after it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - details: the details, in display order.
//   - pal: the styles to draw with.
func drawNowViewDetails(cv *canvas.Canvas, inside *rect, details []nowViewDetail, pal *palette) {
	col := inside.col + nowViewInfoCol

	for i, detail := range details {
		row := inside.row + nowViewDetailRow + i

		nowViewTextAt(cv, inside, col, row, canvas.Fit(detail.label, nowViewValueCol-1), pal.dim)
		nowViewTextAt(cv, inside, col+nowViewValueCol, row, detail.value, pal.muted)
	}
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
func drawNowViewUpNext(cv *canvas.Canvas, inside *rect, next []playback.Entry, pal *palette) {
	if len(next) == 0 {
		return
	}

	header := inside.row + nowViewUpNextRow
	col, end := inside.col+nowViewInfoCol, inside.col+inside.width-nowViewEndInset

	nowViewText(cv, inside, header, upNextHeader, pal.dimBold)

	for i := range min(len(next), nowViewUpNextMax, inside.row+inside.height-header-1) {
		item, row := &next[i].Item, header+1+i
		length := clock(item.Duration)
		lengthCol := end - canvas.Width(length)
		titleCol := col + nowViewUpNextTitleCol

		title := pal.muted
		if i == 0 {
			title = pal.title
		}

		nowViewTextAt(cv, inside, col, row, canvas.Fit(strconv.Itoa(i+1), titleCol-col), pal.dim)
		nowViewTextAt(cv, inside, titleCol, row, canvas.Fit(item.Title, lengthCol-margin-titleCol), title)
		nowViewTextAt(cv, inside, lengthCol, row, length, pal.dim)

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
//   - style: the style of the text.
func nowViewText(cv *canvas.Canvas, inside *rect, row int, text string, style canvas.Style) {
	nowViewTextAt(cv, inside, inside.col+nowViewInfoCol, row, text, style)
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
//   - style: the style of the text.
func nowViewTextAt(cv *canvas.Canvas, inside *rect, col, row int, text string, style canvas.Style) {
	if col < inside.col || row >= inside.row+inside.height {
		return
	}

	cv.Text(col, row, canvas.Fit(text, inside.col+inside.width-nowViewEndInset-col), style, -1)
}
