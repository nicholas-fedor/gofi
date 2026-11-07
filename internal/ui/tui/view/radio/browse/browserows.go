// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// marks is what marks a station row of Browse: the station that plays, the stations that would
// not play, and the favorites.
type marks struct {
	// playing is the current station's item, or the zero item.
	playing *playback.Item
	// streams are the favorite stations' stream addresses.
	streams map[string]bool
	// failed are the stream addresses of the stations that would not play.
	failed map[string]bool
}

// browseRowStyles are the styles of one station row of Browse: the table's, with the country column.
type browseRowStyles struct {
	table.Styles

	// country styles the country code.
	country canvas.Style
}

// drawRows draws the visible stations, or the row that says they are loading, failed to load or
// that the query found none. A station still loading shows a dim ellipsis, and the first one that
// failed to load says so. The marks are:
//   - the playing marker on the station that plays.
//   - the failed mark on a station that would not play, with its row dimmed.
//   - the favorite's mark on a favorite.
//
// A click on a station selects it, and a double-click plays it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rows: where the stations go, the full width of the inside of the panel.
//   - state: Browse's state.
//   - offset: the first visible station.
//   - shown: the station that plays, the stations that would not play, and the favorites.
//   - pal: the styles to draw with.
func drawRows(cv *canvas.Canvas, rows *layout.Rect, state *Browser, offset int, shown *marks, pal *style.Palette) {
	cols := browseLayoutColumns(rows)

	for i := range rows.Height {
		index, row := offset+i, rows.Row+i

		found, ok := state.results.Row(index)
		if !ok {
			note, last := rowNote(state, index, pal)
			table.DrawNote(cv, cols.station.Col, row, note)

			if last {
				return
			}

			continue
		}

		plays := stations.PlaysStream(shown.playing, found.StreamURL())
		mark := table.Row{
			Cells: nil, Note: nil, Playing: plays, Pending: false, Favorite: favorite(&found, shown.streams),
			Failed: !plays && shown.failed[found.StreamURL()],
		}

		styles := browsePlainStyles(&found, shown.playing, pal)
		if mark.Failed {
			styles = styledRow(table.FailedStyles(pal))
		}

		if index == state.results.Cursor() {
			styles = styledRow(table.CursorStyles(pal))
			cv.Fill(rows.Col, row, rows.Width-1, 1, styles.Other)
		}

		table.DrawMarker(cv, rows.Col, row, &mark, &styles.Styles)

		drawCells(cv, row, &cols, &found, &styles)
		cv.Mark(rows.Col, row, rows.Width-1, 1, FoundZone{Index: index})
	}
}

// rowNote returns what a row of the list shows where no station has loaded:
//   - that the directory did not answer.
//   - that the query found none.
//   - that the first stations are on their way.
//   - a dim ellipsis for a station still loading.
//
// Parameters:
//   - state: Browse's state.
//   - index: the row's place in the listing.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note, or nil for a row past the end of the listing.
//   - bool: whether the rows below show nothing.
func rowNote(state *Browser, index int, pal *style.Palette) ([]style.Segment, bool) {
	length, more := state.results.Length()

	switch {
	case state.results.Err() != nil:
		return offline(pal), true
	case length == 0 && !more:
		return table.EmptyRow(browseNoStationsCopy, pal).Note, true
	case index >= length && !more:
		return nil, true
	case length == 0:
		return []style.Segment{
			{Style: pal.Style(theme.Accent, theme.Background, false), Text: style.GlyphLoading},
			{Style: pal.Style(theme.TextDim, theme.Background, false), Text: loadingCopy},
		}, true
	default:
		pending := style.Segment{Style: pal.Style(theme.TextDim, theme.Background, false), Text: style.GlyphPending}

		return []style.Segment{pending}, false
	}
}

// offline returns the note that says the directory did not answer, with the key that asks it
// again.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note.
func offline(pal *style.Palette) []style.Segment {
	return []style.Segment{
		{Style: pal.Style(theme.Error, theme.Background, false), Text: style.GlyphFailed + " " + offlineCopy},
		{Style: pal.Style(theme.TextDim, theme.Background, false), Text: style.Separator + keymap.Refresh},
	}
}

// browsePlainStyles returns the styles of a station row away from the cursor. The name is in the body
// text, or in the playing color for the station that plays. The codec, bitrate, tags and votes
// are in muted text, and the country in text-dim.
//
// Parameters:
//   - found: the station.
//   - playing: the current station's item, or the zero item.
//   - pal: the styles to draw with.
//
// Returns:
//   - rowStyles: the row's styles.
func browsePlainStyles(found *directory.Station, playing *playback.Item, pal *style.Palette) browseRowStyles {
	plain := table.PlainStyles(&table.Row{
		Cells: nil, Note: nil, Playing: stations.PlaysStream(playing, found.StreamURL()), Pending: false,
		Favorite: false, Failed: false,
	}, pal)

	return browseRowStyles{Styles: plain, country: pal.Style(theme.TextDim, theme.Background, false)}
}

// styledRow returns a station row's styles that keep the country column with the others, as the
// row under the cursor and a station that would not play do.
//
// Parameters:
//   - styles: the table's styles of the row.
//
// Returns:
//   - rowStyles: the row's styles.
func styledRow(styles table.Styles) browseRowStyles {
	return browseRowStyles{Styles: styles, country: styles.Other}
}

// favorite reports whether a station Browse found is a favorite: one of the favorite stations
// has its stream address.
//
// Parameters:
//   - found: the station.
//   - streams: the favorite stations' stream addresses.
//
// Returns:
//   - bool: whether it is.
func favorite(found *directory.Station, streams map[string]bool) bool {
	return streams[found.StreamURL()]
}

// drawCells draws the cells of one station row.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row to draw on.
//   - cols: the browseColumns.
//   - found: the station.
//   - styles: the row's styles.
func drawCells(cv *canvas.Canvas, row int, cols *browseColumns, found *directory.Station, styles *browseRowStyles) {
	cells := []struct {
		col   table.Column
		text  string
		style canvas.Style
	}{
		{cols.station, fitCut(found.Name, cols.station.Width, " "), styles.Primary},
		{cols.codec, codecText(found), styles.Other},
		{cols.kbps, browseKbpsText(found), styles.Other},
		{cols.country, found.CountryCode, styles.country},
		{cols.tags, tagsText(found.Tags, cols.tags.Width), styles.Other},
		{cols.votes, format.Thousands(found.Votes), styles.Other},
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
