// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// browseMarks is what marks a station row of Browse: the station that plays, and the favorites.
type browseMarks struct {
	// playing is the current station's item, or the zero item.
	playing *playback.Item
	// streams are the favorite stations' stream addresses.
	streams map[string]bool
}

// drawBrowseRows draws the visible stations, or the row that says they are loading, failed to
// load or that the query found none. A station still loading shows a dim ellipsis, and the first
// one that failed to load says so. The station that plays shows the playing marker, and a
// favorite the favorite's mark in its place. A click on a station selects it, and a double-click
// plays it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rows: where the stations go, the full width of the inside of the panel.
//   - bs: Browse's state.
//   - offset: the first visible station.
//   - marks: the station that plays and the favorites.
//   - pal: the styles to draw with.
func drawBrowseRows(
	cv *canvas.Canvas, rows *layout.Rect, bs *browseState, offset int, marks *browseMarks, pal *style.Palette,
) {
	cols := browseLayout(rows)

	for i := range rows.Height {
		index, row := offset+i, rows.Row+i

		found, ok := bs.results.Row(index)
		if !ok {
			note, last := browseNote(bs, index, pal)
			table.DrawNote(cv, cols.station.Col, row, note)

			if last {
				return
			}

			continue
		}

		styles := browseRowStyles(&found, marks.playing, pal)
		if index == bs.pos.Cursor {
			styles = radioCursorStyles(pal)
			cv.Fill(rows.Col, row, rows.Width-1, 1, styles.other)
		}

		drawRadioMarker(cv, rows.Col, row, browsePlays(marks.playing, &found), browseFavorite(&found, marks.streams),
			&styles)

		drawBrowseCells(cv, row, &cols, &found, &styles)
		cv.Mark(rows.Col, row, rows.Width-1, 1, browseRowZone{index: index})
	}
}

// browseNote returns what a row of the list shows where no station has loaded: that the
// directory did not answer, that the query found none, that the first stations are on their
// way, or a dim ellipsis for a station still loading.
//
// Parameters:
//   - bs: Browse's state.
//   - index: the row's place in the listing.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note, or nil for a row past the end of the listing.
//   - bool: whether the rows below show nothing.
func browseNote(bs *browseState, index int, pal *style.Palette) ([]style.Segment, bool) {
	length, more := bs.results.Length()

	switch {
	case bs.results.Err() != nil:
		return browseOffline(pal), true
	case length == 0 && !more:
		return table.EmptyRow(noBrowseCopy, pal).Note, true
	case index >= length && !more:
		return nil, true
	case length == 0:
		return []style.Segment{
			{Style: pal.Style(theme.Accent, theme.Background, false), Text: style.GlyphLoading},
			{Style: pal.Style(theme.TextDim, theme.Background, false), Text: browseLoadingCopy},
		}, true
	default:
		pending := style.Segment{Style: pal.Style(theme.TextDim, theme.Background, false), Text: style.GlyphPending}

		return []style.Segment{pending}, false
	}
}

// browseOffline returns the note that says the directory did not answer, with the key that asks
// it again.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note.
func browseOffline(pal *style.Palette) []style.Segment {
	return []style.Segment{
		{Style: pal.Style(theme.Error, theme.Background, false), Text: style.GlyphFailed + " " + browseOfflineCopy},
		{Style: pal.Style(theme.TextDim, theme.Background, false), Text: style.Separator + keymap.Refresh},
	}
}

// browseRowStyles returns the styles of a station row away from the cursor: the name in the
// body text, or in the playing color for the station that plays, the codec, bitrate, tags and
// votes in muted text, and the country in text-dim.
//
// Parameters:
//   - found: the station.
//   - playing: the current station's item, or the zero item.
//   - pal: the styles to draw with.
//
// Returns:
//   - radioRowStyles: the row's styles.
func browseRowStyles(found *browser.Station, playing *playback.Item, pal *style.Palette) radioRowStyles {
	plain := table.PlainStyles(&table.Row{
		Cells: nil, Note: nil, Playing: browsePlays(playing, found), Pending: false, Favorite: false,
	}, pal)

	return radioRowStyles{
		primary: plain.Primary, other: plain.Other, country: pal.Style(theme.TextDim, theme.Background, false),
		decoder: plain.Other, marker: plain.Marker, favorite: plain.Favorite,
	}
}

// browsePlays reports whether the current item plays a station Browse found.
//
// Parameters:
//   - playing: the current station's item, or the zero item.
//   - found: the station.
//
// Returns:
//   - bool: whether the item streams the station's stream URL.
func browsePlays(playing *playback.Item, found *browser.Station) bool {
	return playing.Ref != "" && playing.Ref == found.StreamURL()
}

// drawBrowseCells draws the cells of one station row.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row to draw on.
//   - cols: the columns.
//   - found: the station.
//   - styles: the row's styles.
func drawBrowseCells(cv *canvas.Canvas, row int, cols *browseColumns, found *browser.Station, styles *radioRowStyles) {
	cells := []struct {
		col   table.Column
		text  string
		style canvas.Style
	}{
		{cols.station, fitCut(found.Name, cols.station.Width, " "), styles.primary},
		{cols.codec, browseCodecText(found), styles.other},
		{cols.kbps, browseKbpsText(found), styles.other},
		{cols.country, found.CountryCode, styles.country},
		{cols.tags, browseTagsText(found.Tags, cols.tags.Width), styles.other},
		{cols.votes, format.Thousands(found.Votes), styles.other},
	}

	for _, cell := range cells {
		text := canvas.Fit(cell.text, cell.col.Width)

		start := cell.col.Col
		if cell.col.AlignRight {
			start += cell.col.Width - canvas.Width(text)
		}

		cv.Text(start, row, text, cell.style, cell.col.Width)
	}
}
