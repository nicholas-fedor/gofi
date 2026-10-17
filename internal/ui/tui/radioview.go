// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Radio panel layout, from the 120x36 Radio board.
const (
	// radioStreamInset is how far the NOW STREAMING block starts inside the panel.
	radioStreamInset = 1
	// radioButtonStep is a button and the rule before it, which leave the border together.
	radioButtonStep = 2
	// radioBrowseAt is the place of the Browse button among the buttons and the rules.
	radioBrowseAt = 2 * radioButtonStep
)

// Radio view copy, from the 120x36 Radio board.
const (
	// radioStreamLabel heads the block about the playing station.
	radioStreamLabel = "NOW STREAMING"
	// radioAddButton adds a station.
	radioAddButton = " + Add station "
	// radioImportButton imports stations from a playlist.
	radioImportButton = " Import M3U/PLS "
	// radioBrowseButton browses a station directory.
	radioBrowseButton = " Browse › "
	// noStationsCopy is the one row of a list that holds no stations. No board shows it.
	noStationsCopy = "No stations yet"
)

// drawRadio draws the Radio panel: the station list, and below it the NOW STREAMING block while
// a station is current, or Browse in its place while it shows. It changes nothing in rs. The
// update loop keeps the scroll position, and drawing only makes sure the cursor row shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing station and holds its stream title.
//   - rs: the Radio view's state.
//   - pal: the styles to draw with.
func drawRadio(cv *canvas.Canvas, area *layout.Rect, st *playback.State, rs *radioState, pal *style.Palette) {
	if rs.browsing() {
		drawBrowse(cv, area, st, rs.browse, favoriteStreams(rs.stations), pal)

		return
	}

	spec := style.Panel{
		Title: tabRadio.title(), Count: radioStationCount(rs), Footer: "", Background: theme.Background, Toolbar: nil,
		Menus: nil, CountCells: 0, Dashes: 0, Focused: true,
	}

	inside := style.DrawPanel(cv, area, &spec, pal)
	drawRadioButtons(cv, area, &spec, pal)

	cols := radioLayout(&inside)
	tbl := table.Table{
		Columns: []table.Column{cols.station, cols.genre, cols.codec, cols.kbps, cols.country, cols.decoder},
		Rows:    nil, MarkerCol: inside.Col, Cursor: 0, Others: table.MutedFrom,
	}

	// [table.Draw] draws the header and the rule, and the rows below follow this board's colors.
	table.Draw(cv, &inside, &tbl, pal)

	playing, current := player.Station(st)
	streaming := current && radioBlockFits(inside.Height)

	rows := layout.Rect{
		Col: inside.Col, Row: inside.Row + table.HeaderRows, Width: inside.Width,
		Height: inside.Height - table.HeaderRows,
	}
	if streaming {
		rows.Height -= radioStreamGap + radioStreamRows
	}

	rows.Height = max(rows.Height, 0)

	shown := drawRadioStations(cv, &rows, rs, &playing, pal)
	if streaming {
		block := layout.Rect{
			Col: inside.Col + radioStreamInset, Row: rows.Row + shown + radioStreamGap,
			Width: inside.Width - radioStreamInset - 1, Height: radioStreamRows,
		}

		drawRadioStream(cv, &block, st, rs, pal)
	}
}

// radioBlockFits reports whether a panel has room for the list header, the NOW STREAMING block
// and the gap above it.
//
// Parameters:
//   - height: the rows inside the panel.
//
// Returns:
//   - bool: whether the block fits. A panel too low for it shows only the list.
func radioBlockFits(height int) bool {
	return height >= table.HeaderRows+radioStreamGap+radioStreamRows
}

// radioStationCount returns the panel title's count, such as 9 stations.
//
// Parameters:
//   - rs: the Radio view's state.
//
// Returns:
//   - string: the count, or "" until the stations have loaded.
func radioStationCount(rs *radioState) string {
	if !rs.loaded || rs.err != nil {
		return ""
	}

	if len(rs.stations) == 1 {
		return "1 station"
	}

	return strconv.Itoa(len(rs.stations)) + " stations"
}

// drawRadioButtons draws the station buttons over the right of the panel's top border, ending
// next to its corner as the board does. Buttons that would reach the title are left out, the
// last one first. A click on a button with a key does what its key does.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel area.
//   - spec: the panel's borders, whose title and count the buttons keep clear of.
//   - pal: the styles to draw with.
func drawRadioButtons(cv *canvas.Canvas, area *layout.Rect, spec *style.Panel, pal *style.Palette) {
	edge := pal.Style(theme.BorderFocus, theme.Background, false)
	button := pal.Style(theme.Text, theme.SurfaceAlt, false)

	buttons := []style.Segment{
		{Style: pal.Style(theme.AccentFg, theme.Accent, true), Text: radioAddButton},
		{Style: edge, Text: style.GlyphRule},
		{Style: button, Text: radioImportButton},
		{Style: edge, Text: style.GlyphRule},
		{Style: button, Text: radioBrowseButton},
	}

	// titleEnd is the first cell after the title, the count and the space after them.
	titleEnd := area.Col + layout.Margin + canvas.Width(" "+spec.Title) + 1
	if spec.Count != "" {
		titleEnd += canvas.Width(" " + spec.Count)
	}

	for len(buttons) > 0 {
		width := 0
		for _, seg := range buttons {
			width += canvas.Width(seg.Text)
		}

		// At least one cell of the rule stays between the title and the buttons.
		col := area.Col + area.Width - 1 - width
		if col-1 > titleEnd {
			cv.Text(col-1, area.Row, " ", pal.Base, 1)

			for i, seg := range buttons {
				written := cv.Text(col, area.Row, seg.Text, seg.Style, -1)

				if key := radioButtonKey(i); key != "" {
					cv.Mark(col, area.Row, written, 1, radioButtonZone{key: key})
				}

				col += written
			}

			return
		}

		// Drop the last button and the rule before it.
		buttons = buttons[:max(len(buttons)-radioButtonStep, 0)]
	}
}

// drawRadioStations draws the visible stations below the list header, or the row that says they
// failed to load or that there are none. A click on a station selects it, and a double-click plays it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rows: where the rows go, the full width of the inside of the panel.
//   - rs: the Radio view's state.
//   - playing: the current station's item, or the zero item, which marks its row.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: how many rows it drew.
func drawRadioStations(
	cv *canvas.Canvas, rows *layout.Rect, rs *radioState, playing *playback.Item, pal *style.Palette,
) int {
	cols := radioLayout(rows)

	if rs.err != nil {
		if rows.Height < 1 {
			return 0
		}

		table.DrawNote(cv, cols.station.Col, rows.Row, table.FailedRow(pal).Note)

		return 1
	}

	if rs.loaded && len(rs.stations) == 0 {
		if rows.Height < 1 {
			return 0
		}

		table.DrawNote(cv, cols.station.Col, rows.Row, table.EmptyRow(noStationsCopy, pal).Note)

		return 1
	}

	offset := paging.Scrolled(rs.pos.Offset, rs.pos.Cursor, rows.Height, len(rs.stations))
	shown := 0

	for i := offset; i < len(rs.stations) && shown < rows.Height; i++ {
		station := &rs.stations[i]
		row := rows.Row + shown
		styles := radioStyles(station, playing, pal)

		if i == rs.pos.Cursor {
			styles = radioCursorStyles(pal)
			cv.Fill(rows.Col, row, rows.Width-1, 1, styles.other)
		}

		drawRadioMarker(cv, rows.Col, row, radioPlays(playing, station), station.favorite, &styles)

		drawRadioStation(cv, row, &cols, station, &styles)
		cv.Mark(rows.Col, row, rows.Width-1, 1, radioRowZone{index: i})

		shown++
	}

	return shown
}

// radioButtonKey returns the key a button of the Radio panel's border stands for.
//
// Parameters:
//   - button: the button's place among the buttons and the rules between them.
//
// Returns:
//   - string: the key of Add station, Import or Browse, or "" for a rule.
func radioButtonKey(button int) string {
	switch button {
	case 0:
		return radioNewKey
	case radioButtonStep:
		return radioImportKey
	case radioBrowseAt:
		return radioBrowseKey
	default:
		return ""
	}
}

// drawRadioStation draws the cells of one station row.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row to draw on.
//   - cols: the columns.
//   - station: the station.
//   - styles: the row's styles.
func drawRadioStation(cv *canvas.Canvas, row int, cols *radioColumns, station *radioStation, styles *radioRowStyles) {
	cells := []struct {
		col   table.Column
		text  string
		style canvas.Style
	}{
		{cols.station, station.name, styles.primary},
		{cols.genre, station.genre, styles.other},
		{cols.codec, format.Codec(station.codec), styles.other},
		{cols.kbps, radioKbpsText(station), styles.other},
		{cols.country, station.country, styles.country},
		{cols.decoder, radioDecoderText(station.decoder), styles.decoder},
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

// drawRadioStream draws the NOW STREAMING block: the label, the stream title, and the station
// with its codec, bitrate and how long ago the title changed. The codec and the bitrate are what
// the stream said about itself, or the station's stored details while it has said neither.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - block: where the block goes, one row per line.
//   - st: the playback state, which holds the current station, its stream title and what its
//     stream said.
//   - rs: the Radio view's state, which holds the stations and when the title changed.
//   - pal: the styles to draw with.
func drawRadioStream(cv *canvas.Canvas, block *layout.Rect, st *playback.State, rs *radioState, pal *style.Palette) {
	item, _ := player.Station(st)
	parts := []string{item.Title}

	stream := st.Stream
	if stream.Format.Codec == "" && stream.Format.Bitrate <= 0 {
		for i := range rs.stations {
			if rs.stations[i].url == item.Ref {
				stream = stationStream(&rs.stations[i])

				break
			}
		}
	}

	if encoding := radioStreamFormat(&stream); encoding != "" {
		parts = append(parts, encoding)
	}

	if st.StreamTitle != "" {
		parts = append(parts, "title updated "+format.Clock(rs.seen.Sub(rs.since))+" ago")
	}

	lines := [radioStreamRows]style.Segment{
		{Style: pal.Style(theme.TextDim, theme.Background, true), Text: radioStreamLabel},
		{Style: pal.Style(theme.Text, theme.Background, true), Text: st.StreamTitle},
		{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: strings.Join(parts, style.Separator)},
	}

	for i, line := range lines {
		cv.Text(block.Col, block.Row+i, canvas.Fit(line.Text, block.Width), line.Style, -1)
	}
}
