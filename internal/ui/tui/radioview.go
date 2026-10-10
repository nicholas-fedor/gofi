// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// radioColumns are the columns of the station list, left to right.
type radioColumns struct {
	// station is the station's name.
	station column
	// genre is the station's genre.
	genre column
	// codec is the stream's codec.
	codec column
	// kbps is the stream's bitrate, right-aligned.
	kbps column
	// country is the station's country code.
	country column
	// decoder is what decodes the stream.
	decoder column
}

// Station list columns, from the 120x36 Radio board. The columns right of the genre keep to the
// right edge, and the station column takes what the genre leaves.
const (
	// radioColumnGap is the space between two columns.
	radioColumnGap = 2
	// radioGenreWidth is the width of the genre column.
	radioGenreWidth = 23
	// radioCodecWidth is the width of the codec column, which fits HLS/AAC.
	radioCodecWidth = 7
	// radioKbpsWidth is the width of the bitrate column, which fits ~900.
	radioKbpsWidth = 4
	// radioCountryWidth is the width of the country column, which fits its title.
	radioCountryWidth = 4
	// radioDecoderWidth is the width of the decoder column, which fits the longest decoder label.
	radioDecoderWidth = 14
	// radioStreamInset is how far the NOW STREAMING block starts inside the panel.
	radioStreamInset = 1
	// radioButtonStep is a button and the rule before it, which leave the border together.
	radioButtonStep = 2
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
)

// drawRadio draws the Radio panel: the station list, and below it the NOW STREAMING block while
// a station is current. It changes nothing in rs. The update loop keeps the scroll position,
// and drawing only makes sure the cursor row shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing station and holds its stream title.
//   - rs: the Radio view's state.
//   - pal: the styles to draw with.
func drawRadio(cv *canvas.Canvas, area *rect, st *playback.State, rs *radioState, pal *palette) {
	spec := panelSpec{
		title: tabRadio.title(), count: radioStationCount(rs), footer: "", background: theme.Background, toolbar: nil,
		menus: nil, countCells: 0, dashes: 0, focused: true,
	}

	inside := drawPanel(cv, area, &spec, pal)
	drawRadioButtons(cv, area, &spec, pal)

	cols := radioLayout(&inside)
	tbl := table{
		columns: []column{cols.station, cols.genre, cols.codec, cols.kbps, cols.country, cols.decoder},
		rows:    nil, markerCol: inside.col, cursor: 0, others: mutedFrom,
	}

	// drawTable draws the header and the rule, and the rows below follow this board's colors.
	drawTable(cv, &inside, &tbl, pal)

	playing, current := radioCurrent(st)
	streaming := current && radioBlockFits(inside.height)

	rows := rect{col: inside.col, row: inside.row + headerRows, width: inside.width, height: inside.height - headerRows}
	if streaming {
		rows.height -= radioStreamGap + radioStreamRows
	}

	rows.height = max(rows.height, 0)

	shown := drawRadioStations(cv, &rows, rs, &playing, pal)
	if streaming {
		block := rect{
			col: inside.col + radioStreamInset, row: rows.row + shown + radioStreamGap,
			width: inside.width - radioStreamInset - 1, height: radioStreamRows,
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
	return height >= headerRows+radioStreamGap+radioStreamRows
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
func drawRadioButtons(cv *canvas.Canvas, area *rect, spec *panelSpec, pal *palette) {
	edge := pal.style(theme.BorderFocus, theme.Background, false)
	button := pal.style(theme.Text, theme.SurfaceAlt, false)

	buttons := []segment{
		{style: pal.style(theme.AccentFg, theme.Accent, true), text: radioAddButton},
		{style: edge, text: glyphRule},
		{style: button, text: radioImportButton},
		{style: edge, text: glyphRule},
		{style: button, text: radioBrowseButton},
	}

	// titleEnd is the first cell after the title, the count and the space after them.
	titleEnd := area.col + margin + canvas.Width(" "+spec.title) + 1
	if spec.count != "" {
		titleEnd += canvas.Width(" " + spec.count)
	}

	for len(buttons) > 0 {
		width := 0
		for _, seg := range buttons {
			width += canvas.Width(seg.text)
		}

		// At least one cell of the rule stays between the title and the buttons.
		col := area.col + area.width - 1 - width
		if col-1 > titleEnd {
			cv.Text(col-1, area.row, " ", pal.base, 1)

			for i, seg := range buttons {
				written := cv.Text(col, area.row, seg.text, seg.style, -1)

				if key := radioButtonKey(i); key != "" {
					cv.Mark(col, area.row, written, 1, radioButtonZone{key: key})
				}

				col += written
			}

			return
		}

		// Drop the last button and the rule before it.
		buttons = buttons[:max(len(buttons)-radioButtonStep, 0)]
	}
}

// radioLayout places the columns of the station list inside a panel.
//
// Parameters:
//   - inside: the inside of the panel.
//
// Returns:
//   - radioColumns: the columns.
func radioLayout(inside *rect) radioColumns {
	// The decoder ends one cell before the border, as the rule below the header does.
	decoderCol := inside.col + inside.width - 1 - radioDecoderWidth
	countryCol := decoderCol - radioColumnGap - radioCountryWidth
	kbpsCol := countryCol - radioColumnGap - radioKbpsWidth
	codecCol := kbpsCol - radioColumnGap - radioCodecWidth
	genreCol := codecCol - radioColumnGap - radioGenreWidth
	stationCol := inside.col + margin

	stationWidth := max(genreCol-radioColumnGap-stationCol, 0)

	return radioColumns{
		station: column{title: "Station", col: stationCol, width: stationWidth, alignRight: false},
		genre:   column{title: "Genre", col: genreCol, width: radioGenreWidth, alignRight: false},
		codec:   column{title: "Codec", col: codecCol, width: radioCodecWidth, alignRight: false},
		kbps:    column{title: "kbps", col: kbpsCol, width: radioKbpsWidth, alignRight: true},
		country: column{title: "Ctry", col: countryCol, width: radioCountryWidth, alignRight: false},
		decoder: column{title: "Decoder", col: decoderCol, width: radioDecoderWidth, alignRight: false},
	}
}

// drawRadioStations draws the visible stations below the list header, or the row that says they
// failed to load. A click on a station selects it, and a double-click plays it.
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
func drawRadioStations(cv *canvas.Canvas, rows *rect, rs *radioState, playing *playback.Item, pal *palette) int {
	cols := radioLayout(rows)

	if rs.err != nil {
		if rows.height < 1 {
			return 0
		}

		drawNote(cv, cols.station.col, rows.row, failedRow(pal).note)

		return 1
	}

	offset := scrolled(rs.pos.offset, rs.pos.cursor, rows.height)
	shown := 0

	for i := offset; i < len(rs.stations) && shown < rows.height; i++ {
		station := &rs.stations[i]
		row := rows.row + shown
		styles := radioStyles(station, playing, pal)

		if i == rs.pos.cursor {
			styles = radioCursorStyles(pal)
			cv.Fill(rows.col, row, rows.width-1, 1, styles.other)
		}

		if radioPlays(playing, station) {
			cv.Text(rows.col, row, glyphPlaying, styles.marker, 1)
		}

		drawRadioStation(cv, row, &cols, station, &styles)
		cv.Mark(rows.col, row, rows.width-1, 1, radioRowZone{index: i})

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
//   - string: the key of Add station or Import, or "" for a rule and for Browse, which has none.
func radioButtonKey(button int) string {
	switch button {
	case 0:
		return radioNewKey
	case radioButtonStep:
		return radioImportKey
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
		col   column
		text  string
		style canvas.Style
	}{
		{cols.station, station.name, styles.primary},
		{cols.genre, station.genre, styles.other},
		{cols.codec, codecText(station.codec), styles.other},
		{cols.kbps, radioKbpsText(station), styles.other},
		{cols.country, station.country, styles.country},
		{cols.decoder, radioDecoderText(station.decoder), styles.decoder},
	}

	for _, cell := range cells {
		text := canvas.Fit(cell.text, cell.col.width)

		start := cell.col.col
		if cell.col.alignRight {
			start += cell.col.width - canvas.Width(text)
		}

		cv.Text(start, row, text, cell.style, cell.col.width)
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
func drawRadioStream(cv *canvas.Canvas, block *rect, st *playback.State, rs *radioState, pal *palette) {
	item, _ := radioCurrent(st)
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

	if format := radioStreamFormat(&stream); format != "" {
		parts = append(parts, format)
	}

	if st.StreamTitle != "" {
		parts = append(parts, "title updated "+clock(rs.seen.Sub(rs.since))+" ago")
	}

	lines := [radioStreamRows]segment{
		{style: pal.style(theme.TextDim, theme.Background, true), text: radioStreamLabel},
		{style: pal.style(theme.Text, theme.Background, true), text: st.StreamTitle},
		{style: pal.style(theme.TextMuted, theme.Background, false), text: strings.Join(parts, separator)},
	}

	for i, line := range lines {
		cv.Text(block.col, block.row+i, canvas.Fit(line.text, block.width), line.style, -1)
	}
}
