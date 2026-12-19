// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse/filters"
)

// marks is what marks a station row of Browse: the station that plays, the stations that would
// not play, and the favorites.
type marks struct {
	// playing is the current station's item, or the zero item.
	playing *queue.Item
	// streams are the favorite stations' stream addresses.
	streams map[string]bool
	// failed are the stream addresses of the stations that would not play.
	failed map[string]bool
}

// rowStyles are the styles of one station row of Browse: the table's, with the country column.
type rowStyles struct { // betteralign:ignore // The lint rule for embedded fields puts the table's styles first.
	table.Styles

	// country styles the country code.
	country canvas.Style
}

// columns are the columns of Browse's station list, left to right.
type columns struct {
	// station is the station's name.
	station table.Column
	// codec is the stream's codec.
	codec table.Column
	// kbps is the stream's bitrate, right-aligned.
	kbps table.Column
	// country is the station's country code.
	country table.Column
	// tags are the station's tags.
	tags table.Column
	// votes counts the station's votes, right-aligned.
	votes table.Column
}

// Browse list columns, from the 120x36 Browse board. The codec, bitrate, country and votes keep
// their widths, and the station and the tags share what they leave as the board does.
const (
	// nameGap is the space between a station's name and its codec, one cell on the board.
	nameGap = 1
	// codecWidth is the width of the codec column, which fits AAC+.
	codecWidth = 5
	// kbpsWidth is the width of the bitrate column, which fits 1441.
	kbpsWidth = 4
	// countryWidth is the width of the country column, which fits its title.
	countryWidth = 4
	// votesWidth is the width of the votes column, which fits 9,999,999.
	votesWidth = 9
	// stationShare is the station column's share of the width the station and the tags share.
	// The board splits 60 cells into 34 and 26.
	stationShare = 17
	// tagsShare is the tags column's share.
	tagsShare = 13
	// hlsCopy names the codec of a stream sent over HLS, whose codec the directory does not know.
	hlsCopy = "HLS"
	// unknownCodec is the directory's value for a codec it does not know.
	unknownCodec = "UNKNOWN"
	// tagsJoin joins a station's tags.
	tagsJoin = ", "
)

// all returns the columns, left to right.
//
// Returns:
//   - []table.Column: the columns.
func (c *columns) all() []table.Column {
	return []table.Column{c.station, c.codec, c.kbps, c.country, c.tags, c.votes}
}

// drawRows draws the visible stations, or the row that says they are loading, failed to load or
// that the query found none. A station still loading shows as bars, and the first one that failed
// to load says so. The marks are:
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
	cols := layoutColumns(rows)

	for i := range rows.Height {
		index, row := offset+i, rows.Row+i

		found, ok := state.results.Row(index)
		if !ok {
			note, last := rowNote(state, index, pal)
			if note == nil && !last {
				table.DrawBars(cv, row, cols.all(), pal)

				continue
			}

			table.DrawNote(cv, cols.station.Col, row, note)

			if last {
				return
			}

			continue
		}

		plays := stations.PlaysStream(shown.playing, found.StreamURL())
		mark := table.Row{
			Cells: nil, Tag: "", Note: nil, Playing: plays, Pending: false, Favorite: favorite(&found, shown.streams),
			Failed: !plays && shown.failed[found.StreamURL()], Selected: false,
		}

		styles := plainStyles(&found, shown.playing, pal)
		if mark.Failed {
			failed := table.FailedStyles(pal)

			styles = styledRow(&failed)
		}

		if index == state.results.Cursor() {
			cursor := table.CursorStyles(pal)

			styles = styledRow(&cursor)
			cv.Fill(rows.Col, row, rows.Width-1, 1, styles.Other)
		}

		table.DrawMarker(cv, rows.Col, row, &mark, &styles.Styles)

		drawCells(cv, row, &cols, &found, &styles)
		cv.MarkHover(rows.Col, row, rows.Width-1, 1, foundZone{Index: index})
	}
}

// rowNote returns what a row of the list shows where no station has loaded:
//   - that the directory did not answer.
//   - that the query found none.
//   - that the first stations are loading.
//   - no note for a station still loading, which shows as bars.
//
// Parameters:
//   - state: Browse's state.
//   - index: the row's place in the listing.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note, or nil for a station still loading or a row past the end of the
//     listing.
//   - bool: whether the rows below show nothing.
func rowNote(state *Browser, index int, pal *style.Palette) ([]style.Segment, bool) {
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
		return nil, false
	}
}

// offline returns the note that says the directory did not answer, with the key that queries it
// again.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note.
func offline(pal *style.Palette) []style.Segment {
	return []style.Segment{
		{Style: pal.Style(theme.Error, theme.Background, false), Text: style.GlyphFailed + " " + filters.OfflineCopy},
		{Style: pal.Style(theme.TextDim, theme.Background, false), Text: style.Separator + keymap.Refresh},
	}
}

// plainStyles returns the styles of a station row away from the cursor. The name is in the body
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
func plainStyles(found *directory.Station, playing *queue.Item, pal *style.Palette) rowStyles {
	plain := table.PlainStyles(&table.Row{
		Cells: nil, Tag: "", Note: nil, Playing: stations.PlaysStream(playing, found.StreamURL()), Pending: false,
		Favorite: false, Failed: false, Selected: false,
	}, pal)

	return rowStyles{Styles: plain, country: pal.Style(theme.TextDim, theme.Background, false)}
}

// styledRow returns a station row's styles that keep the country column with the others, as the
// row under the cursor and a station that would not play do.
//
// Parameters:
//   - styles: the table's styles of the row.
//
// Returns:
//   - rowStyles: the row's styles.
func styledRow(styles *table.Styles) rowStyles {
	return rowStyles{Styles: *styles, country: styles.Other}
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
func drawCells(cv *canvas.Canvas, row int, cols *columns, found *directory.Station, styles *rowStyles) {
	cells := []struct {
		col   table.Column
		text  string
		style canvas.Style
	}{
		{cols.station, fitCut(found.Name, cols.station.Width, " "), styles.Primary},
		{cols.codec, codecText(found), styles.Other},
		{cols.kbps, kbpsText(found), styles.Other},
		{cols.country, found.CountryCode, styles.country},
		{cols.tags, tagsText(found.Tags, cols.tags.Width), styles.Other},
		{cols.votes, format.Thousands(found.Votes), styles.Other},
	}

	for _, cell := range cells {
		cell.col.DrawValue(cv, row, cell.text, cell.style)
	}
}

// layoutColumns places the columns of Browse's station list inside its panel.
//
// Parameters:
//   - inside: the inside of the panel.
//
// Returns:
//   - columns: the columns.
func layoutColumns(inside *layout.Rect) columns {
	// The votes end one cell before the border, as the rule below the header does.
	votesCol := inside.Col + inside.Width - 1 - votesWidth
	stationCol := inside.Col + layout.Margin
	fixed := nameGap + codecWidth + table.StationGap + kbpsWidth + table.StationGap + countryWidth +
		table.StationGap

	shared := max(votesCol-table.StationGap-stationCol-fixed, 0)
	tagsWidth := shared * tagsShare / (stationShare + tagsShare)
	stationWidth := shared - tagsWidth

	codecCol := stationCol + stationWidth + nameGap
	kbpsCol := codecCol + codecWidth + table.StationGap
	countryCol := kbpsCol + kbpsWidth + table.StationGap
	tagsCol := countryCol + countryWidth + table.StationGap

	return columns{
		station: table.Column{Title: "Station", Col: stationCol, Width: stationWidth, AlignRight: false},
		codec:   table.Column{Title: "Codec", Col: codecCol, Width: codecWidth, AlignRight: false},
		kbps:    table.Column{Title: "kbps", Col: kbpsCol, Width: kbpsWidth, AlignRight: true},
		country: table.Column{Title: "Ctry", Col: countryCol, Width: countryWidth, AlignRight: false},
		tags:    table.Column{Title: "Tags", Col: tagsCol, Width: tagsWidth, AlignRight: false},
		votes:   table.Column{Title: "Votes", Col: votesCol, Width: votesWidth, AlignRight: true},
	}
}

// codecText returns a station's codec as Browse lists it. It is the codec as the directory names
// it, or HLS for a stream sent over HLS. It is nothing when the directory does not know it.
//
// Parameters:
//   - found: the station.
//
// Returns:
//   - string: the codec, such as AAC+, or "".
func codecText(found *directory.Station) string {
	switch {
	case found.HLS:
		return hlsCopy
	case strings.EqualFold(found.Codec, unknownCodec):
		return ""
	default:
		return found.Codec
	}
}

// kbpsText returns a station's bitrate as Browse lists it.
//
// Parameters:
//   - found: the station.
//
// Returns:
//   - string: the bitrate in kbps, or "" when the directory does not know it.
func kbpsText(found *directory.Station) string {
	if found.Bitrate <= 0 {
		return ""
	}

	return strconv.Itoa(found.Bitrate)
}

// tagsText returns a station's tags as Browse lists them, joined by commas. It cuts them short
// with an ellipsis as [canvas.Fit] does, leaving out the comma and the space a cut would end on.
//
// Parameters:
//   - tags: the station's tags, most telling first.
//   - width: the column's width.
//
// Returns:
//   - string: the tags.
func tagsText(tags []string, width int) string {
	return fitCut(strings.Join(tags, tagsJoin), width, tagsJoin)
}

// fitCut fits text to width cells as [canvas.Fit] does. It leaves out the characters of trim
// that a cut text would end on before its ellipsis, as the Browse board cuts its names and tags.
//
// Parameters:
//   - text: the text.
//   - width: the most cells the result may take.
//   - trim: the characters a cut text does not end on, such as a space.
//
// Returns:
//   - string: text when it fits, or its start and an ellipsis.
func fitCut(text string, width int, trim string) string {
	if canvas.Width(text) <= width || width <= 0 {
		return canvas.Fit(text, width)
	}

	cut := strings.TrimRight(strings.TrimSuffix(canvas.Fit(text, width), style.GlyphPending), trim)

	return cut + style.GlyphPending
}
