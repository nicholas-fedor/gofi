// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// browsePlace is where a filter picker shows on Browse's filter row.
type browsePlace struct {
	// kind is the picker.
	kind pickKind
	// col is the first cell of its label.
	col int
	// value is the first cell of its value, which its menu's names line up under.
	value int
	// width is the cells the label, the value and the menu arrow take.
	width int
}

// Browse layout, from the 120x36 Browse board, in rows inside the panel.
const (
	// browseFilterRow is the row of the filter pickers, below the search field.
	browseFilterRow = 1
	// browseTableRow is the row of the list header, below the filters and a blank row.
	browseTableRow = 3
	// browseHead is how many rows inside the panel hold no station: the search field, the
	// filters, the blank row, the header and the rule.
	browseHead = browseTableRow + headerRows
	// browseSearchWidth is the width of the search field's fill.
	browseSearchWidth = 32
	// browseSearchText is how far the search text starts inside the fill, after the slash.
	browseSearchText = 3
)

// Browse copy, from the Browse boards.
const (
	// browseTitle is the panel's title and the last part of the breadcrumb.
	browseTitle = "Browse"
	// browseSearchCopy is the hint in the empty search field.
	browseSearchCopy = "Search stations…"
	// browseLoadingCopy follows glyphLoading while the first stations load.
	browseLoadingCopy = " loading stations from radio-browser.info…"
	// browseOfflineCopy follows glyphFailed when the directory does not answer.
	browseOfflineCopy = "radio-browser.info offline"
	// noBrowseCopy is the one row of a query that found no station. No board shows it.
	noBrowseCopy = "No stations found"
	// browseBackHint names the key that goes back to the Radio list, as the album detail's does.
	browseBackHint = detailBackHint
)

// browseHints are the view keys at the right of the search row, the back hint last.
var browseHints = []string{"enter play", "a add to stations", favoriteKey + " favorite", browseBackHint}

// drawBrowse draws Browse in the Radio panel's place: the search field and the view keys, the
// filter pickers, the stations found, the count in the title, the visible range in the bottom
// border, the sort picker in the top border, and the menu of the open picker over them. It
// changes nothing in bs: the update loop keeps the scroll position, and drawing only makes sure
// the cursor row shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing station.
//   - bs: Browse's state.
//   - streams: the favorite stations' stream addresses, which mark their stations.
//   - pal: the styles to draw with.
func drawBrowse(
	cv *canvas.Canvas, area *rect, st *playback.State, bs *browseState, streams map[string]bool, pal *palette,
) {
	length, _ := bs.results.length()
	visible := max(area.height-borderCells-browseHead, 0)
	offset := scrolled(bs.pos.offset, bs.pos.cursor, visible, bs.results.bound())

	spec := panelSpec{
		title: browseTitle, count: browseCount(bs), footer: "", background: theme.Background, toolbar: nil,
		menus: browseSortMenus(bs, pal), countCells: 0, dashes: 0, focused: true,
	}

	if length > 0 {
		spec.footer = rangeText(offset, visible, length, countText(bs.results))
	}

	inside := drawPanel(cv, area, &spec, pal)
	sortCol := menusCol(area, spec.menus)

	cv.Mark(sortCol, area.row, menusWidth(spec.menus), 1, browsePickerZone{kind: pickSort})
	drawBrowseSearch(cv, &inside, bs, pal)

	places := drawBrowseFilters(cv, &inside, bs, pal)

	if inside.height >= browseHead {
		cols := browseLayout(&inside)
		head := rect{col: inside.col, row: inside.row + browseTableRow, width: inside.width, height: headerRows}
		rows := rect{col: inside.col, row: head.row + headerRows, width: inside.width, height: visible}
		playing, _ := radioCurrent(st)

		drawTable(cv, &head, &table{columns: cols.all(), rows: nil, markerCol: inside.col, cursor: 0, others: 1}, pal)
		drawBrowseRows(cv, &rows, bs, offset, &browseMarks{playing: &playing, streams: streams}, pal)
	}

	switch {
	case !bs.picker.open:
	case bs.picker.kind == pickSort:
		drawBrowseMenu(cv, area, sortCol+canvas.Width(sortPrefix), bs, pal)
	default:
		for _, place := range places {
			if place.kind == bs.picker.kind {
				hang := rect{
					col: area.col, row: inside.row + browseFilterRow, width: area.width,
					height: area.row + area.height - inside.row - browseFilterRow,
				}

				drawBrowseMenu(cv, &hang, place.value, bs, pal)
			}
		}
	}
}

// browseCount returns the panel title's count, such as 250 stations, or 100+ stations while more
// may follow.
//
// Parameters:
//   - bs: Browse's state.
//
// Returns:
//   - string: the count, or "" while no station has loaded.
func browseCount(bs *browseState) string {
	length, _ := bs.results.length()
	if length == 0 {
		return ""
	}

	return countText(bs.results) + " " + noun(length, "station")
}

// browseSortMenus returns the sort picker of the panel's top border, in the accent color while
// its menu is open.
//
// Parameters:
//   - bs: Browse's state.
//   - pal: the styles to draw with.
//
// Returns:
//   - []segment: the picker's label and its value.
func browseSortMenus(bs *browseState, pal *palette) []segment {
	value := pal.style(theme.TextMuted, theme.Background, false)
	if bs.picker.open && bs.picker.kind == pickSort {
		value = pal.style(theme.Accent, theme.Background, false)
	}

	return []segment{
		{style: pal.style(theme.TextDim, theme.Background, false), text: sortPrefix},
		{style: value, text: bs.filters.value(pickSort) + menuArrow},
	}
}

// drawBrowseSearch draws the search row: the field with its slash and the search text, the hint
// while it is empty, or the caret while it has focus, and the view keys at the right, left out
// where they would reach the field. A click on the field puts the focus in it, and a click on
// the back hint goes back to the Radio list.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - bs: Browse's state.
//   - pal: the styles to draw with.
func drawBrowseSearch(cv *canvas.Canvas, inside *rect, bs *browseState, pal *palette) {
	col, row := inside.col+1, inside.row
	width := max(min(browseSearchWidth, inside.width-borderCells), 0)
	fill := pal.style(theme.Text, theme.SurfaceAlt, false)
	room := max(width-browseSearchText-caretCells, 0)
	text := col + browseSearchText

	cv.Fill(col, row, width, 1, fill)
	cv.Text(col+1, row, "/", pal.style(theme.Accent, theme.SurfaceAlt, true), 1)

	switch {
	case bs.typing:
		before, after := bs.query.shown()
		if canvas.Width(before)+canvas.Width(after) > room {
			before, after = canvas.FitTail(before, room), ""
		}

		text += cv.Text(text, row, before, fill, -1)

		cv.Text(text, row, glyphCaret, pal.style(theme.Accent, theme.SurfaceAlt, false), caretCells)
		cv.Text(text+caretCells, row, after, fill, max(col+width-text-caretCells, 0))
	case bs.query.empty():
		cv.Text(text, row, canvas.Fit(browseSearchCopy, room), pal.style(theme.TextDim, theme.SurfaceAlt, false), room)
	default:
		cv.Text(text, row, canvas.FitTail(bs.query.text(), room), fill, room)
	}

	cv.Mark(col, row, width, 1, browseSearchZone{})

	hint := strings.Join(browseHints, separator)
	start := inside.col + inside.width - 1 - canvas.Width(hint)

	if start > col+width {
		cv.Text(start, row, hint, pal.style(theme.TextDim, theme.Background, false), -1)
		cv.Mark(start+canvas.Width(hint)-canvas.Width(browseBackHint), row, canvas.Width(browseBackHint), 1,
			browseBackZone{})
	}
}

// drawBrowseFilters draws the filter pickers on the row below the search field: each one's label
// in text-dim, then its value and the menu arrow in the pickers' muted color, or in the accent
// while its menu is open, with a dot between them. A picker that does not fit is left out. A
// click on a picker opens its menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - bs: Browse's state.
//   - pal: the styles to draw with.
//
// Returns:
//   - []browsePlace: where each picker shows.
func drawBrowseFilters(cv *canvas.Canvas, inside *rect, bs *browseState, pal *palette) []browsePlace {
	col, row, end := inside.col+1, inside.row+browseFilterRow, inside.col+inside.width-1
	label := pal.style(theme.TextDim, theme.Background, false)
	muted := pal.style(theme.TextMuted, theme.Background, false)
	places := make([]browsePlace, 0, int(pickCodec))

	for _, kind := range []pickKind{pickTag, pickCountry, pickLanguage, pickCodec} {
		value := muted
		if bs.picker.open && bs.picker.kind == kind {
			value = pal.style(theme.Accent, theme.Background, false)
		}

		lead, shown := "", bs.filters.value(kind)+menuArrow
		if len(places) > 0 {
			lead = separator
		}

		width := canvas.Width(lead + kind.label() + " " + shown)
		if col+width > end {
			break
		}

		col += cv.Text(col, row, lead, muted, -1)

		place := browsePlace{kind: kind, col: col, value: col + canvas.Width(kind.label()+" "), width: 0}

		cv.Text(place.col, row, kind.label()+" ", label, -1)

		col = place.value + cv.Text(place.value, row, shown, value, -1)
		place.width = col - place.col
		places = append(places, place)

		cv.Mark(place.col, row, place.width, 1, browsePickerZone{kind: kind})
	}

	return places
}

// drawBrowseMenu draws the open picker's menu under its picker, as the sort menu hangs under the
// Albums panel's sort picker: any and the choices, each tag, country and language with its count
// of stations.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - hang: the rect whose top row holds the picker. The menu shows on the rows below it.
//   - picker: the column of the picker's value, which the names line up under.
//   - bs: Browse's state.
//   - pal: the styles to draw with.
func drawBrowseMenu(cv *canvas.Canvas, hang *rect, picker int, bs *browseState, pal *palette) {
	plain := pal.style(theme.Text, theme.Surface, false)
	dim := pal.style(theme.TextDim, theme.Surface, false)
	choices := bs.choices(bs.picker.kind)
	rows := make([]menuRow, 0, len(choices))

	for _, choice := range choices {
		shown := menuRow{
			mark: "", name: choice.name, label: "", markStyle: plain, nameStyle: plain,
			labelStyle: pal.style(theme.TextMuted, theme.Surface, false),
		}

		if choice.count > 0 {
			shown.label = thousands(choice.count)
		}

		if choice.note {
			shown.nameStyle = dim
		}

		rows = append(rows, shown)
	}

	layout := menuLayout{
		rows: rows, cursor: bs.picker.cursor, inset: sortNameInset, chrome: sortChrome, end: 0, labelCells: 0,
		rule: 0,
	}

	drawMenu(cv, hang, picker, &layout, pal)
}
