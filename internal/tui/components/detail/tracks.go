// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TrackRow returns the table row of a track: its number, its title and its length.
//
// Parameters:
//   - number: the number the track shows, such as 6 or 2-6.
//   - track: the track.
//   - playing: whether the track plays.
//
// Returns:
//   - table.Row: the row, marked when the track plays.
func TrackRow(number string, track *catalog.Track, playing bool) table.Row {
	return table.Row{
		Cells:    []string{number, track.Title, format.Length(track.Duration)},
		Tag:      "",
		Note:     nil,
		Playing:  playing,
		Pending:  false,
		Favorite: false, Failed: false, Selected: false,
	}
}

// trackStyles returns the styles of a track row away from the cursor: a dim number, the title in
// the body text or the playing color, and a muted length. A row the user picked draws every column
// in the accent, its title bold while it plays. A row that cannot play, such as a gofi playlist's
// entry whose source is gone, is dim throughout.
//
// Parameters:
//   - data: the row, whose playing flag brightens the title and whose pending flag dims it.
//   - pal: the styles to draw with.
//
// Returns:
//   - table.Styles: the row's styles, by column.
func trackStyles(data *table.Row, pal *style.Palette) table.Styles {
	title := pal.Text
	if data.Playing {
		title = pal.Style(theme.Playing, theme.Background, true)
	}

	favorite := pal.Style(theme.Accent, theme.Background, false)

	if data.Selected {
		return table.Styles{
			Primary: favorite, Secondary: pal.Style(theme.Accent, theme.Background, data.Playing), Other: favorite,
			Tag: pal.Dim, Marker: pal.Style(theme.Playing, theme.Background, false), Favorite: favorite,
			Failed: pal.Style(theme.Error, theme.Background, false), Selected: favorite, Scrolls: false,
		}
	}

	if data.Pending {
		return table.Styles{
			Primary: pal.Dim, Secondary: pal.Dim, Other: pal.Dim, Tag: pal.Dim, Marker: pal.Dim, Favorite: favorite,
			Failed: pal.Dim, Selected: favorite, Scrolls: false,
		}
	}

	return table.Styles{
		Primary:   pal.Dim,
		Secondary: title,
		Other:     pal.Muted,
		Tag:       pal.Dim,
		Marker:    pal.Style(theme.Playing, theme.Background, false),
		Favorite:  favorite,
		Failed:    pal.Style(theme.Error, theme.Background, false),
		Selected:  favorite,
		Scrolls:   false,
	}
}

// TrackTable lays out the track columns: the playing marker at the left edge, the track number
// right-aligned after it, the title, and the length ending one cell before the border. The number
// column widens for numbers longer than 3 cells, such as 1-01 on an album of several discs. It
// then starts a cell further right, so a cell always parts the marker from the number, as the
// board of the two-disc album shows. The title moves right with the number's end.
//
// Parameters:
//   - area: the part of the panel the table takes.
//   - numbers: the numbers the tracks show, in order.
//
// Returns:
//   - table.Table: the columns and the marker column, with no rows.
func TrackTable(area *layout.Rect, numbers []string) table.Table {
	width := numberWidth
	for _, number := range numbers {
		width = max(width, canvas.Width(number))
	}

	numberAt := area.Col + numberCol
	if width > numberWidth {
		numberAt++
	}

	lengthCol := area.Col + area.Width - 1 - table.LengthWidth
	titleAt := numberAt + width + layout.Margin

	return table.Table{
		Columns: []table.Column{
			{Title: "#", Col: numberAt, Width: width, AlignRight: true},
			{Title: "Title", Col: titleAt, Width: lengthCol - layout.Margin - titleAt, AlignRight: false},
			{Title: table.LengthTitle, Col: lengthCol, Width: table.LengthWidth, AlignRight: true},
		},
		Rows:      nil,
		MarkerCol: area.Col,
		Cursor:    0,
		Others:    table.MutedFrom,
		Title:     1,
	}
}

// drawTracks draws the header, the rule and the visible tracks. While the tracks load or after
// they failed to, one row says so. A list that loaded empty has one row too, when the page has a
// row for it. A click on a track selects it, and a double-click plays from it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the part of the panel the table takes.
//   - page: what the panel shows.
//   - pal: the styles to draw with.
func drawTracks(cv *canvas.Canvas, area *layout.Rect, page *Page, pal *style.Palette) {
	tbl := page.Columns(area)
	header := pal.Style(theme.TextMuted, theme.Background, true)

	for _, col := range tbl.Columns {
		title := canvas.Fit(col.Title, col.Width)

		start := col.Col
		if col.AlignRight {
			start += col.Width - canvas.Width(title)
		}

		cv.Text(start, area.Row, title, header, -1)
	}

	// The rule leaves the last inside cell free, as the design does.
	style.DrawRule(cv, area.Col, area.Row+1, area.Width-1, pal.Border)

	first := area.Row + table.HeaderRows

	if note := noteOf(page, pal); note != nil {
		table.DrawNote(cv, tbl.Columns[1].Col, first, note)

		return
	}

	list := page.List
	visible := area.Height - table.HeaderRows
	offset := list.Pos.Shown(visible, len(list.Tracks))

	for i := range visible {
		at := offset + i
		if at >= len(list.Tracks) {
			break
		}

		row := first + i
		data := page.Row(at)

		data.Selected = list.Selection.Has(at)

		styles := trackStyles(&data, pal)
		if at == list.Pos.Cursor {
			styles = cursorStyles(pal)
			cv.Fill(area.Col, row, area.Width-1, 1, styles.Primary)
			table.MarkCursor(cv, tbl.Columns[1].Col, row)
		}

		table.DrawRow(cv, row, &tbl, &data, &styles)
		cv.MarkHover(area.Col, row, area.Width-1, 1, RowZone{Index: at})
	}

	scrollbar.Draw(cv, &scrollbar.Bar{
		ID: barID{}, Track: table.Gutter(area), First: offset, Visible: visible, Total: len(list.Tracks),
		Focused: !pal.Blurred,
	}, pal)
}

// noteOf returns the one row a detail shows in place of its tracks: that they failed to load, that
// they are loading, or that the list is empty when the page has a row for that.
//
// Parameters:
//   - page: what the panel shows.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note, or nil once tracks show.
func noteOf(page *Page, pal *style.Palette) []style.Segment {
	switch list := page.List; {
	case list.Err != nil:
		return table.FailedRow(pal).Note
	case !list.Loaded:
		return []style.Segment{
			{Style: pal.Accent, Text: style.GlyphLoading},
			{Style: pal.Muted, Text: page.Loading + style.GlyphPending},
		}
	case len(list.Tracks) == 0 && page.Empty != "":
		return table.EmptyRow(page.Empty, pal).Note
	default:
		return nil
	}
}

// cursorStyles returns the styles of the track row under the cursor, with the title bold. The
// title scrolls where it is cut while its panel has the focus.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - table.Styles: the row's styles, by column.
func cursorStyles(pal *style.Palette) table.Styles {
	return table.Styles{
		Primary: pal.Cursor, Secondary: pal.CursorBold, Other: pal.Cursor, Tag: pal.Cursor, Marker: pal.Cursor,
		Favorite: pal.Cursor, Failed: pal.Cursor, Selected: pal.Cursor, Scrolls: !pal.Blurred,
	}
}
