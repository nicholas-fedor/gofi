// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Radio panel layout, from the 120x36 Radio board.
const (
	// streamInset is how far the NOW STREAMING block starts inside the panel.
	streamInset = 1
	// buttonStep is a button and the rule before it, which leave the border together.
	buttonStep = 2
	// browseAt is the place of the Browse button among the buttons and the rules.
	browseAt = 2 * buttonStep
)

// Radio view copy, from the 120x36 Radio board.
const (
	// title is the view's name, which titles its panel and starts its breadcrumb.
	title = "Radio"
	// helpTitle heads the view's keys in the help overlay.
	helpTitle = "RADIO"
	// streamLabel heads the block about the playing station.
	streamLabel = "NOW STREAMING"
	// addButton adds a station.
	addButton = " + Add station "
	// importButton imports stations from a playlist.
	importButton = " Import M3U/PLS "
	// browseButton browses a station directory.
	browseButton = " Browse › "
	// noStationsCopy is the one row of a list that holds no stations. No board shows it.
	noStationsCopy = "No stations yet"
)

// Draw draws the Radio panel, or Browse in its place while Browse shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: the playback state, which marks the playing station and holds its stream title.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	if s.browse.Showing() {
		streams := browse.Streams{Favorites: s.favoriteStreams(), Failed: s.failedStreams()}

		s.browse.Draw(cv, area, frame.Playback, &streams, pal)

		return
	}

	drawList(cv, area, frame.Playback, s, pal)
}

// drawList draws the Radio panel: the station list, and below it the NOW STREAMING block while a
// station is current. It changes nothing in state. The update loop keeps the scroll position, and
// drawing only makes sure the cursor row shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing station and holds its stream title.
//   - state: the Radio view's state.
//   - pal: the styles to draw with.
func drawList(cv *canvas.Canvas, area *layout.Rect, st *playback.State, state *State, pal *style.Palette) {
	spec := style.Panel{
		Title: title, Count: stationCount(state), Picked: "", Footer: "", Background: theme.Background, Toolbar: nil,
		Menus: nil, CountCells: 0, Dashes: 0, Focused: true,
	}

	inside := style.DrawPanel(cv, area, &spec, pal)
	drawButtons(cv, area, &spec, pal)

	cols := layoutColumns(&inside)
	tbl := table.Table{
		Columns: []table.Column{cols.station, cols.genre, cols.codec, cols.kbps, cols.country, cols.decoder},
		Rows:    nil, MarkerCol: inside.Col, Cursor: 0, Others: table.MutedFrom,
	}

	// [table.Draw] draws the header and the rule, and the rows below follow this board's colors.
	table.Draw(cv, &inside, &tbl, pal)

	playing, current := stations.Current(st)
	streaming := current && blockFits(inside.Height)

	rows := layout.Rect{
		Col: inside.Col, Row: inside.Row + table.HeaderRows, Width: inside.Width,
		Height: inside.Height - table.HeaderRows,
	}
	if streaming {
		rows.Height -= streamGap + streamRows
	}

	rows.Height = max(rows.Height, 0)

	shown := drawStations(cv, &rows, state, &playing, pal)
	if streaming {
		block := layout.Rect{
			Col: inside.Col + streamInset, Row: rows.Row + shown + streamGap,
			Width: inside.Width - streamInset - 1, Height: streamRows,
		}

		drawStream(cv, &block, st, state, pal)
	}
}

// blockFits reports whether a panel has room for the list header, the NOW STREAMING block and
// the gap above it.
//
// Parameters:
//   - height: the rows inside the panel.
//
// Returns:
//   - bool: whether the block fits. A panel too low for it shows only the list.
func blockFits(height int) bool {
	return height >= table.HeaderRows+streamGap+streamRows
}

// stationCount returns the panel title's count, such as 9 stations.
//
// Parameters:
//   - state: the Radio view's state.
//
// Returns:
//   - string: the count, or "" until the stations have loaded.
func stationCount(state *State) string {
	if !state.loaded || state.err != nil {
		return ""
	}

	if len(state.stations) == 1 {
		return "1 station"
	}

	return strconv.Itoa(len(state.stations)) + " stations"
}

// drawButtons draws the station buttons over the right of the panel's top border, ending next
// to its corner as the board does. Buttons that would reach the title are left out, the last one
// first. A click on a button does what its key does.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel area.
//   - spec: the panel's borders, whose title and count the buttons keep clear of.
//   - pal: the styles to draw with.
func drawButtons(cv *canvas.Canvas, area *layout.Rect, spec *style.Panel, pal *style.Palette) {
	edge := pal.Style(theme.BorderFocus, theme.Background, false)
	button := pal.Style(theme.Text, theme.SurfaceAlt, false)

	buttons := []style.Segment{
		{Style: pal.Style(theme.AccentFg, theme.Accent, true), Text: addButton},
		{Style: edge, Text: style.GlyphRule},
		{Style: button, Text: importButton},
		{Style: edge, Text: style.GlyphRule},
		{Style: button, Text: browseButton},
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

				if key := buttonKey(i); key != "" {
					cv.Mark(col, area.Row, written, 1, buttonZone{Key: key})
				}

				col += written
			}

			return
		}

		// Drop the last button and the rule before it.
		buttons = buttons[:max(len(buttons)-buttonStep, 0)]
	}
}

// drawStations draws the visible stations below the list header, or the row that says they
// failed to load or that there are none. A station that would not play shows the failed mark,
// and its row dims. A click on a station selects it, and a double-click plays it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rows: where the rows go, the full width of the inside of the panel.
//   - state: the Radio view's state.
//   - playing: the current station's item, or the zero item, which marks its row.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: how many rows it drew.
func drawStations(cv *canvas.Canvas, rows *layout.Rect, state *State, playing *queue.Item, pal *style.Palette) int {
	cols := layoutColumns(rows)

	if state.err != nil {
		if rows.Height < 1 {
			return 0
		}

		table.DrawNote(cv, cols.station.Col, rows.Row, table.FailedRow(pal).Note)

		return 1
	}

	if state.loaded && len(state.stations) == 0 {
		if rows.Height < 1 {
			return 0
		}

		table.DrawNote(cv, cols.station.Col, rows.Row, table.EmptyRow(noStationsCopy, pal).Note)

		return 1
	}

	offset := state.pos.Shown(rows.Height, len(state.stations))
	shown := 0

	for i := offset; i < len(state.stations) && shown < rows.Height; i++ {
		station := &state.stations[i]
		row := rows.Row + shown
		marks, styles := rowLook(station, playing, state.failed, pal)

		if i == state.pos.Cursor {
			styles = cursorStyles(pal)
			cv.Fill(rows.Col, row, rows.Width-1, 1, styles.Other)
		}

		table.DrawMarker(cv, rows.Col, row, &marks, &styles.Styles)

		drawStation(cv, row, &cols, station, &styles)
		cv.Mark(rows.Col, row, rows.Width-1, 1, rowZone{Index: i})

		shown++
	}

	scrollbar.Draw(cv, &scrollbar.Bar{
		ID: listBar{}, Track: layout.Rect{Col: rows.Col + rows.Width - 1, Row: rows.Row, Width: 1, Height: rows.Height},
		First: offset, Visible: rows.Height, Total: len(state.stations), Focused: !pal.Blurred,
	}, pal)

	return shown
}

// buttonKey returns the key a button of the Radio panel's border stands for.
//
// Parameters:
//   - button: the button's place among the buttons and the rules between them.
//
// Returns:
//   - string: the key of Add station, Import or Browse, or "" for a rule.
func buttonKey(button int) string {
	switch button {
	case 0:
		return keymap.New
	case buttonStep:
		return keymap.Import
	case browseAt:
		return keymap.Browse
	default:
		return ""
	}
}

// drawStation draws the cells of one station row.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row to draw on.
//   - cols: the columns.
//   - station: the station.
//   - styles: the row's styles.
func drawStation(cv *canvas.Canvas, row int, cols *columns, station *listedStation, styles *rowStyles) {
	cells := []struct {
		col   table.Column
		text  string
		style canvas.Style
	}{
		{cols.station, station.Name, styles.Primary},
		{cols.genre, station.Genre, styles.Other},
		{cols.codec, format.Codec(station.Codec), styles.Other},
		{cols.kbps, kbpsText(station), styles.Other},
		{cols.country, station.Country, styles.country},
		{cols.decoder, decoderText(station.Decoder), styles.decoder},
	}

	for _, cell := range cells {
		cell.col.DrawValue(cv, row, cell.text, cell.style)
	}
}

// drawStream draws the NOW STREAMING block: the label, the stream title, and the station with its
// codec, bitrate and how long ago the title changed. The codec and the bitrate are what the stream
// said about itself, or the station's stored details while it has said neither.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - block: where the block goes, one row per line.
//   - st: the playback state, which holds the current station, its stream title and what its
//     stream said.
//   - state: the Radio view's state, which holds the stations and when the title changed.
//   - pal: the styles to draw with.
func drawStream(cv *canvas.Canvas, block *layout.Rect, st *playback.State, state *State, pal *style.Palette) {
	item, _ := stations.Current(st)
	parts := []string{item.Title}

	stream := st.Stream
	if stream.Format.Codec == "" && stream.Format.Bitrate <= 0 {
		for i := range state.stations {
			if state.stations[i].URL == item.Ref {
				stream = stationStream(&state.stations[i])

				break
			}
		}
	}

	if encoding := streamFormat(&stream); encoding != "" {
		parts = append(parts, encoding)
	}

	if st.StreamTitle != "" {
		parts = append(parts, "title updated "+format.Clock(state.seen.Sub(state.since))+" ago")
	}

	lines := [streamRows]style.Segment{
		{Style: pal.Style(theme.TextDim, theme.Background, true), Text: streamLabel},
		{Style: pal.Style(theme.Text, theme.Background, true), Text: st.StreamTitle},
		{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: strings.Join(parts, style.Separator)},
	}

	for i, line := range lines {
		cv.Text(block.Col, block.Row+i, canvas.Fit(line.Text, block.Width), line.Style, -1)
	}
}
