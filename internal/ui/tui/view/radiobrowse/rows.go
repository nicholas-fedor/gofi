// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiobrowse

import (
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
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

// drawRows draws the visible stations, or the row that says they are loading, failed to load or
// that the query found none. A station still loading shows a dim ellipsis, and the first one that
// failed to load says so. The station that plays shows the playing marker, a station that would
// not play the failed mark with its row dimmed, and a favorite the favorite's mark. A click on a
// station selects it, and a double-click plays it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rows: where the stations go, the full width of the inside of the panel.
//   - state: Browse's state.
//   - offset: the first visible station.
//   - shown: the station that plays, the stations that would not play, and the favorites.
//   - pal: the styles to draw with.
func drawRows(cv *canvas.Canvas, rows *layout.Rect, state *State, offset int, shown *marks, pal *style.Palette) {
	cols := layoutColumns(rows)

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

		mark := radio.RowMarks{
			Playing: plays(shown.playing, &found), Failed: false, Favorite: favorite(&found, shown.streams),
		}

		mark.Failed = !mark.Playing && shown.failed[found.StreamURL()]

		styles := plainStyles(&found, shown.playing, pal)
		if mark.Failed {
			styles = radio.FailedStyles(pal)
		}

		if index == state.results.Cursor() {
			styles = radio.CursorStyles(pal)
			cv.Fill(rows.Col, row, rows.Width-1, 1, styles.Other)
		}

		radio.DrawMarker(cv, rows.Col, row, mark, &styles)

		drawCells(cv, row, &cols, &found, &styles)
		cv.Mark(rows.Col, row, rows.Width-1, 1, RowZone{Index: index})
	}
}

// rowNote returns what a row of the list shows where no station has loaded: that the directory
// did not answer, that the query found none, that the first stations are on their way, or a dim
// ellipsis for a station still loading.
//
// Parameters:
//   - state: Browse's state.
//   - index: the row's place in the listing.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note, or nil for a row past the end of the listing.
//   - bool: whether the rows below show nothing.
func rowNote(state *State, index int, pal *style.Palette) ([]style.Segment, bool) {
	length, more := state.results.Length()

	switch {
	case state.results.Err() != nil:
		return offline(pal), true
	case length == 0 && !more:
		return table.EmptyRow(noStationsCopy, pal).Note, true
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

// plainStyles returns the styles of a station row away from the cursor: the name in the body
// text, or in the playing color for the station that plays, the codec, bitrate, tags and votes
// in muted text, and the country in text-dim.
//
// Parameters:
//   - found: the station.
//   - playing: the current station's item, or the zero item.
//   - pal: the styles to draw with.
//
// Returns:
//   - radio.RowStyles: the row's styles.
func plainStyles(found *directory.Station, playing *playback.Item, pal *style.Palette) radio.RowStyles {
	plain := table.PlainStyles(&table.Row{
		Cells: nil, Note: nil, Playing: plays(playing, found), Pending: false, Favorite: false,
	}, pal)

	return radio.RowStyles{
		Primary: plain.Primary, Other: plain.Other, Country: pal.Style(theme.TextDim, theme.Background, false),
		Decoder: plain.Other, Marker: plain.Marker, Favorite: plain.Favorite,
		Failed: pal.Style(theme.Error, theme.Background, false),
	}
}

// plays reports whether the current item plays a station Browse found.
//
// Parameters:
//   - playing: the current station's item, or the zero item.
//   - found: the station.
//
// Returns:
//   - bool: whether the item streams the station's stream URL.
func plays(playing *playback.Item, found *directory.Station) bool {
	return playing.Ref != "" && playing.Ref == found.StreamURL()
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
//   - cols: the columns.
//   - found: the station.
//   - styles: the row's styles.
func drawCells(cv *canvas.Canvas, row int, cols *columns, found *directory.Station, styles *radio.RowStyles) {
	cells := []struct {
		col   table.Column
		text  string
		style canvas.Style
	}{
		{cols.station, fitCut(found.Name, cols.station.Width, " "), styles.Primary},
		{cols.codec, codecText(found), styles.Other},
		{cols.kbps, kbpsText(found), styles.Other},
		{cols.country, found.CountryCode, styles.Country},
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
