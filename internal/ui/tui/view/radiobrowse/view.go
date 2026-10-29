// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiobrowse

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Look is what Browse draws with beside the playback state and its own state. It holds the
// favorite stations and the stations that would not play, which Browse marks. It also holds the
// zones of its pickers' menus.
type Look struct {
	// Favorites are the favorite stations' stream addresses.
	Favorites map[string]bool
	// Failed are the stream addresses of the stations that would not play.
	Failed map[string]bool
	// Zones are the zones the caller acts on.
	Zones *Zones
}

// Zones are the zones of the open picker's menu, whose clicks and wheel the caller takes as it
// takes those of its own menus.
type Zones struct {
	// MenuBox is the zone of the menu's box.
	MenuBox any
	// MenuItem returns the zone of the menu's entry at a place.
	MenuItem func(index int) any
}

// place is where a filter picker shows on Browse's filter row.
type place struct {
	// kind is the picker.
	kind Picker
	// col is the first cell of its label.
	col int
	// value is the first cell of its value, which its menu's names line up under.
	value int
	// width is the cells the label, the value and the menu arrow take.
	width int
}

// Browse layout, from the 120x36 Browse board, in rows inside the panel.
const (
	// filterRow is the row of the filter pickers, below the search field.
	filterRow = 1
	// tableRow is the row of the list header, below the filters and a blank row.
	tableRow = 3
	// head is how many rows inside the panel hold no station: the search field, the filters, the
	// blank row, the header and the rule.
	head = tableRow + table.HeaderRows
	// searchWidth is the width of the search field's fill.
	searchWidth = 32
	// searchText is how far the search text starts inside the fill, after the slash.
	searchText = 3
)

// Browse copy, from the Browse boards.
const (
	// Title is the panel's title and the last part of the breadcrumb.
	Title = "Browse"
	// searchCopy is the hint in the empty search field.
	searchCopy = "Search stations…"
	// loadingCopy follows style.GlyphLoading while the first stations load.
	loadingCopy = " loading stations from radio-browser.info…"
	// offlineCopy follows style.GlyphFailed when the directory does not answer.
	offlineCopy = "radio-browser.info offline"
	// noStationsCopy is the one row of a query that found no station. No board shows it.
	noStationsCopy = "No stations found"
	// backHint names the key that goes back to the Radio list, as the album detail's back hint
	// does.
	backHint = "esc back"
	// sortLabel is the label of the sort picker in the top border, as the Albums panel labels
	// its own.
	sortLabel = "sort "
)

// hints are the view keys at the right of the search row, the back hint last.
var hints = []string{"enter play", "a add to stations", keymap.Favorite + " favorite", backHint}

// Draw draws Browse in the Radio panel's place:
//   - the search field and the view keys.
//   - the filter pickers and the stations found.
//   - the count in the title and the sort picker in the top border.
//   - the visible range in the bottom border.
//   - the menu of the open picker over them.
//
// It changes nothing in state. The update loop keeps the scroll position, and drawing only makes
// sure the cursor row shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing station.
//   - state: Browse's state.
//   - look: the favorite stations and the zones of the pickers' menus.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, area *layout.Rect, st *playback.State, state *State, look *Look, pal *style.Palette) {
	length, _ := state.results.Length()
	visible := max(area.Height-style.BorderCells-head, 0)
	offset := state.results.Visible(visible).Offset

	spec := style.Panel{
		Title: Title, Count: stationCount(state), Footer: "", Background: theme.Background, Toolbar: nil,
		Menus: sortMenus(state, pal), CountCells: 0, Dashes: 0, Focused: true,
	}

	if length > 0 {
		spec.Footer = paging.RangeText(offset, visible, length, state.results.Count())
	}

	inside := style.DrawPanel(cv, area, &spec, pal)
	sortCol := style.MenusCol(area, spec.Menus)

	cv.Mark(sortCol, area.Row, style.MenusWidth(spec.Menus), 1, PickerZone{Picker: PickSort})
	drawSearch(cv, &inside, state, pal)

	places := drawFilters(cv, &inside, state, pal)

	if inside.Height >= head {
		cols := layoutColumns(&inside)
		header := layout.Rect{
			Col: inside.Col, Row: inside.Row + tableRow, Width: inside.Width, Height: table.HeaderRows,
		}
		rows := layout.Rect{Col: inside.Col, Row: header.Row + table.HeaderRows, Width: inside.Width, Height: visible}
		playing, _ := player.Station(st)

		tbl := table.Table{Columns: cols.all(), Rows: nil, MarkerCol: inside.Col, Cursor: 0, Others: 1}
		table.Draw(cv, &header, &tbl, pal)
		drawRows(cv, &rows, state, offset, &marks{playing: &playing, streams: look.Favorites, failed: look.Failed}, pal)
	}

	switch {
	case !state.picker.open:
	case state.picker.kind == PickSort:
		drawMenu(cv, area, sortCol+canvas.Width(sortLabel), state, look.Zones, pal)
	default:
		for _, at := range places {
			if at.kind == state.picker.kind {
				hang := layout.Rect{
					Col: area.Col, Row: inside.Row + filterRow, Width: area.Width,
					Height: area.Row + area.Height - inside.Row - filterRow,
				}

				drawMenu(cv, &hang, at.value, state, look.Zones, pal)
			}
		}
	}
}

// stationCount returns the panel title's count, such as 250 stations, or 100+ stations while
// more may follow.
//
// Parameters:
//   - state: Browse's state.
//
// Returns:
//   - string: the count, or "" while no station has loaded.
func stationCount(state *State) string {
	length, _ := state.results.Length()
	if length == 0 {
		return ""
	}

	return state.results.Count() + " " + format.Noun(length, "station")
}

// sortMenus returns the sort picker of the panel's top border, in the accent color while its menu
// is open.
//
// Parameters:
//   - state: Browse's state.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the picker's label and its value.
func sortMenus(state *State, pal *style.Palette) []style.Segment {
	value := pal.Style(theme.TextMuted, theme.Background, false)
	if state.picker.open && state.picker.kind == PickSort {
		value = pal.Style(theme.Accent, theme.Background, false)
	}

	return []style.Segment{
		{Style: pal.Style(theme.TextDim, theme.Background, false), Text: sortLabel},
		{Style: value, Text: state.filters.value(PickSort) + style.MenuArrow},
	}
}

// drawSearch draws the search row. The field shows its slash and the search text. It shows the
// hint while it is empty, or the caret while it has focus. The view keys show at the right, left
// out where they would reach the field. A click on the field puts the focus in it. A click on
// the back hint goes back to the Radio list.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - state: Browse's state.
//   - pal: the styles to draw with.
func drawSearch(cv *canvas.Canvas, inside *layout.Rect, state *State, pal *style.Palette) {
	col, row := inside.Col+1, inside.Row
	width := max(min(searchWidth, inside.Width-style.BorderCells), 0)
	fill := pal.Style(theme.Text, theme.SurfaceAlt, false)
	room := max(width-searchText-style.CaretCells, 0)
	text := col + searchText

	cv.Fill(col, row, width, 1, fill)
	cv.Text(col+1, row, "/", pal.Style(theme.Accent, theme.SurfaceAlt, true), 1)

	switch {
	case state.typing:
		before, after := state.query.Shown()
		if canvas.Width(before)+canvas.Width(after) > room {
			before, after = canvas.FitTail(before, room), ""
		}

		text += cv.Text(text, row, before, fill, -1)

		cv.Text(text, row, style.GlyphCaret, pal.Style(theme.Accent, theme.SurfaceAlt, false), style.CaretCells)
		cv.Text(text+style.CaretCells, row, after, fill, max(col+width-text-style.CaretCells, 0))
	case state.query.Empty():
		cv.Text(text, row, canvas.Fit(searchCopy, room), pal.Style(theme.TextDim, theme.SurfaceAlt, false), room)
	default:
		cv.Text(text, row, canvas.FitTail(state.query.Text(), room), fill, room)
	}

	cv.Mark(col, row, width, 1, SearchZone{})

	hint := strings.Join(hints, style.Separator)
	start := inside.Col + inside.Width - 1 - canvas.Width(hint)

	if start > col+width {
		cv.Text(start, row, hint, pal.Style(theme.TextDim, theme.Background, false), -1)
		cv.Mark(start+canvas.Width(hint)-canvas.Width(backHint), row, canvas.Width(backHint), 1, BackZone{})
	}
}

// drawFilters draws the filter pickers on the row below the search field, with a dot between
// them. Each one's label is in text-dim. Its value and the menu arrow follow in the pickers'
// muted color, or in the accent while its menu is open. A picker that does not fit is left out.
// A click on a picker opens its menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - state: Browse's state.
//   - pal: the styles to draw with.
//
// Returns:
//   - []place: where each picker shows.
func drawFilters(cv *canvas.Canvas, inside *layout.Rect, state *State, pal *style.Palette) []place {
	col, row, end := inside.Col+1, inside.Row+filterRow, inside.Col+inside.Width-1
	label := pal.Style(theme.TextDim, theme.Background, false)
	muted := pal.Style(theme.TextMuted, theme.Background, false)
	places := make([]place, 0, int(PickCodec))

	for _, kind := range []Picker{PickTag, PickCountry, PickLanguage, PickCodec} {
		value := muted
		if state.picker.open && state.picker.kind == kind {
			value = pal.Style(theme.Accent, theme.Background, false)
		}

		lead, shown := "", state.filters.value(kind)+style.MenuArrow
		if len(places) > 0 {
			lead = style.Separator
		}

		width := canvas.Width(lead + kind.label() + " " + shown)
		if col+width > end {
			break
		}

		col += cv.Text(col, row, lead, muted, -1)

		at := place{kind: kind, col: col, value: col + canvas.Width(kind.label()+" "), width: 0}

		cv.Text(at.col, row, kind.label()+" ", label, -1)

		col = at.value + cv.Text(at.value, row, shown, value, -1)
		at.width = col - at.col
		places = append(places, at)

		cv.Mark(at.col, row, at.width, 1, PickerZone{Picker: kind})
	}

	return places
}

// drawMenu draws the open picker's menu under its picker, as the sort menu hangs under the Albums
// panel's sort picker. The menu holds any and the choices. Each tag, country and language shows
// its count of stations.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - hang: the rect whose top row holds the picker. The menu shows on the rows below it.
//   - picker: the column of the picker's value, which the names line up under.
//   - state: Browse's state.
//   - zones: the zones of the menu's box and entries.
//   - pal: the styles to draw with.
func drawMenu(cv *canvas.Canvas, hang *layout.Rect, picker int, state *State, zones *Zones, pal *style.Palette) {
	plain := pal.Style(theme.Text, theme.Surface, false)
	dim := pal.Style(theme.TextDim, theme.Surface, false)
	entries := state.choices(state.picker.kind)
	rows := make([]menu.Row, 0, len(entries))

	for _, entry := range entries {
		shown := menu.Row{
			Mark: "", Name: entry.name, Label: "", MarkStyle: plain, NameStyle: plain,
			LabelStyle: pal.Style(theme.TextMuted, theme.Surface, false),
		}

		if entry.count > 0 {
			shown.Label = format.Thousands(entry.count)
		}

		if entry.note {
			shown.NameStyle = dim
		}

		rows = append(rows, shown)
	}

	geometry := menu.Layout{
		BoxTag: zones.MenuBox, ItemTag: zones.MenuItem, Rows: rows, Cursor: state.picker.cursor,
		Inset: menu.PlainInset, Chrome: menu.PlainChrome, End: 0, LabelCells: 0, Rule: 0,
	}

	menu.Draw(cv, hang, picker, &geometry, pal)
}
