// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// searchColumns are the columns of the search results inside a panel.
type searchColumns struct {
	// first is the column of names and titles.
	first int
	// second is the column of details, such as an album's artist and year.
	second int
	// end is the column just right of the last text, which keeps the last inside cell free.
	end int
	// firstWidth is the width of names and titles.
	firstWidth int
	// secondWidth is the width of details.
	secondWidth int
}

// itemStyles are the styles of one result row.
type itemStyles struct {
	// primary styles names and titles.
	primary canvas.Style
	// muted styles an album's artist and year, and a track's album.
	muted canvas.Style
	// dim styles an artist's album count and a track's length.
	dim canvas.Style
	// mark styles the favorite's mark in the gutter left of the title.
	mark canvas.Style
}

// Search panel layout, from the design boards.
const (
	// searchTitle is the panel name.
	searchTitle = "Search"
	// resultInset is the space between the panel's inside edge and the text.
	resultInset = 1
	// searchSecondInset is how far left of the middle of the panel the details start.
	searchSecondInset = 4
	// searchSecondMax caps the width of details, so a track's length keeps to the right.
	searchSecondMax = 30
	// searchLengthRoom is the room kept right of a track's album for its length.
	searchLengthRoom = 8
	// searchRuleGap is the space either side of a header's rule.
	searchRuleGap = 1
	// seeAll leads a group's status when its source can show more matches on its own.
	seeAll = "see all › · "
	// errorPrefix leads the status of a group whose search failed.
	errorPrefix = "error: "
	// noResultsCopy is the row below the groups of a search that found nothing. No board shows
	// it.
	noResultsCopy = "No results"
)

// drawSearch draws the Search panel: its title and counts, and the results of every group, the
// favorite albums and tracks marked, with one dim row below the groups once the search has found
// nothing. A click on a result selects it and a double-click plays or opens it, and a click on a
// group's header searches its source alone, or every source again while one is searched. The
// cursor row marks where its title shows, for the Add to playlist menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - state: the search to show.
//   - marks: which matches are favorites.
//   - pal: the styles to draw with.
func drawSearch(cv *canvas.Canvas, area *layout.Rect, state *searchState, marks *favoriteMarks, pal *style.Palette) {
	rows := area.Height - style.BorderCells
	lines, at := state.frame(rows)
	first := scrollTo(state.offset, at, rows, len(lines))

	inside := style.DrawPanel(cv, area, &style.Panel{
		Title:      searchTitle,
		Count:      state.counts(),
		Footer:     state.footer(lines, first, rows),
		Toolbar:    nil,
		Menus:      nil,
		Background: theme.Background,
		CountCells: 0,
		Dashes:     0,
		Focused:    true,
	}, pal)

	cols := columnsFor(&inside)
	plain := itemStyles{primary: pal.Text, muted: pal.Muted, dim: pal.Dim, mark: pal.Accent}
	selected := itemStyles{primary: pal.CursorBold, muted: pal.CursorBold, dim: pal.CursorBold, mark: pal.Cursor}

	for i := 0; i < inside.Height && first+i < len(lines); i++ {
		row, line := inside.Row+i, &lines[first+i]

		if first+i == at {
			drawSearchCursor(cv, &inside, row, &cols, state, line, marks, &selected)

			continue
		}

		markSearchLine(cv, &inside, row, state, line)

		switch line.what {
		case lineItem:
			drawSearchItem(cv, row, &cols, state, line, &plain)
			drawSearchMark(cv, row, &cols, state, line, marks, &plain)
		case lineHeader:
			drawSearchHeader(cv, row, &cols, state, &state.groups[line.group], pal)
		case lineLabel:
			drawSearchLabel(cv, row, &cols, state, line, pal)
		default:
			// Blank lines stay empty.
		}
	}

	if row := inside.Row + len(lines) - first; state.nothingFound() && row < inside.Row+inside.Height {
		table.DrawNote(cv, cols.first, row, table.EmptyRow(noResultsCopy, pal).Note)
	}
}

// drawSearchCursor draws the match under the cursor in the selection colors across the panel,
// with its favorite's mark, and marks where its title shows, for the Add to playlist menu, under
// the row's own zone, which takes the clicks on the title.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - row: the canvas row of the line.
//   - cols: the columns of the results.
//   - state: the search the line belongs to.
//   - line: the line.
//   - marks: which matches are favorites.
//   - selected: the styles of the cursor row.
func drawSearchCursor(cv *canvas.Canvas, inside *layout.Rect, row int, cols *searchColumns, state *searchState,
	line *searchLine, marks *favoriteMarks, selected *itemStyles,
) {
	table.MarkCursor(cv, cols.first, row)
	markSearchLine(cv, inside, row, state, line)

	cv.Fill(inside.Col, row, inside.Width-1, 1, selected.primary)
	drawSearchItem(cv, row, cols, state, line, selected)
	drawSearchMark(cv, row, cols, state, line, marks, selected)
}

// markSearchLine marks a line of the results that takes clicks: a result, or a group's header.
//
// Parameters:
//   - cv: the canvas to mark.
//   - inside: the inside of the panel.
//   - row: the canvas row of the line.
//   - state: the search the line belongs to.
//   - line: the line.
func markSearchLine(cv *canvas.Canvas, inside *layout.Rect, row int, state *searchState, line *searchLine) {
	key := state.groups[line.group].source.Key

	switch line.what {
	case lineItem:
		pick := searchPick{key: key, kind: line.kind, index: line.index}

		cv.Mark(inside.Col, row, inside.Width-1, 1, searchRowZone{pick: pick})
	case lineHeader:
		cv.Mark(inside.Col, row, inside.Width-1, 1, searchGroupZone{key: key})
	case lineLabel, lineBlank:
		// Labels and blank lines take no clicks.
	default:
		// No other lines exist.
	}
}

// footer describes the rows that show when one source is searched, such as "1–21 of 74".
//
// Parameters:
//   - lines: the lines of the results.
//   - first: the first line that shows.
//   - rows: how many lines show.
//
// Returns:
//   - string: the description, or "" when every source is searched or there are no rows.
func (s *searchState) footer(lines []searchLine, first, rows int) string {
	if s.scope == "" {
		return ""
	}

	before, shown, total := 0, 0, 0

	for i := range lines {
		if lines[i].what != lineItem {
			continue
		}

		total++

		switch {
		case i < first:
			before++
		case i < first+rows:
			shown++
		default:
			// Rows below the panel count only toward the total.
		}
	}

	return paging.RangeText(before, shown, total, format.Thousands(total))
}

// columnsFor returns the columns of the results inside a panel. The details start a little
// left of the middle, as the boards at 80 and 120 columns place them.
//
// Parameters:
//   - inside: the inside of the panel.
//
// Returns:
//   - searchColumns: the columns.
func columnsFor(inside *layout.Rect) searchColumns {
	first := inside.Col + resultInset
	second := inside.Col + inside.Width/2 - searchSecondInset
	end := inside.Col + inside.Width - 1

	return searchColumns{
		first:       first,
		second:      second,
		end:         end,
		firstWidth:  second - layout.Margin - first,
		secondWidth: min(end-searchLengthRoom-second, searchSecondMax),
	}
}

// drawSearchHeader draws a group's header: the source's name and count, a rule and the status
// at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row.
//   - cols: the columns of the results.
//   - state: the search, which decides whether the status offers to see all.
//   - group: the group.
//   - pal: the styles to draw with.
func drawSearchHeader(cv *canvas.Canvas, row int, cols *searchColumns, state *searchState, group *searchGroup,
	pal *style.Palette,
) {
	name := pal.Style(theme.Text, theme.Background, true)
	if group.status == searchOut {
		name = pal.Dim
	}

	col := cols.first + cv.Text(cols.first, row, canvas.Fit(group.source.Name, cols.firstWidth), name, -1)

	if group.status == searchDone {
		col += cv.Text(col, row, " "+format.Thousands(resultCount(&group.results)), pal.Dim, -1)
	}

	lead := ""
	if state.scope == "" && resultCount(&group.results) > 0 {
		lead = seeAll
	}

	status := statusSegments(group, lead, cols.end-col-2*searchRuleGap-1, pal)

	start := cols.end
	for _, seg := range status {
		start -= canvas.Width(seg.Text)
	}

	style.DrawRule(cv, col+searchRuleGap, row, start-searchRuleGap-col-searchRuleGap, pal.Border)

	for _, seg := range status {
		start += cv.Text(start, row, seg.Text, seg.Style, -1)
	}
}

// drawSearchMark draws the favorite's mark in the one-cell gutter left of a match's title, on a
// favorite album or track.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row.
//   - cols: the columns of the results.
//   - state: the search the match belongs to.
//   - line: the match's line.
//   - marks: which matches are favorites.
//   - styles: the styles of the row.
func drawSearchMark(cv *canvas.Canvas, row int, cols *searchColumns, state *searchState, line *searchLine,
	marks *favoriteMarks, styles *itemStyles,
) {
	if searchFavorite(state, line, marks) {
		cv.Text(cols.first-resultInset, row, style.GlyphFavorite, styles.mark, 1)
	}
}

// drawSearchLabel draws the label of a kind of match and how many matches of it the group
// found, such as "ARTISTS 1", or "VIDEOS 10" for a YouTube group's tracks.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row.
//   - cols: the columns of the results.
//   - state: the search the label belongs to.
//   - line: the label's line.
//   - pal: the styles to draw with.
func drawSearchLabel(cv *canvas.Canvas, row int, cols *searchColumns, state *searchState, line *searchLine,
	pal *style.Palette,
) {
	col := cols.first + cv.Text(cols.first, row, kindLabel(&state.groups[line.group], line.kind), pal.DimBold, -1)
	count := kindCount(&state.groups[line.group].results, line.kind)

	cv.Text(col, row, " "+format.Thousands(count), pal.Dim, -1)
}

// statusSegments returns a group's status for the right of its header.
//
// Parameters:
//   - group: the group.
//   - lead: the text before the time of a finished search, or "".
//   - room: the most cells an error may take.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the status, left to right.
func statusSegments(group *searchGroup, lead string, room int, pal *style.Palette) []style.Segment {
	switch group.status {
	case searchSearching:
		return []style.Segment{{Style: pal.Dim, Text: "searching…"}}
	case searchDone:
		took := style.Segment{Style: pal.Dim, Text: tookText(group.took)}
		if lead == "" {
			return []style.Segment{took}
		}

		return []style.Segment{{Style: pal.Muted, Text: lead}, took}
	case searchTimedOut:
		return []style.Segment{{Style: pal.Style(theme.Warning, theme.Background, false), Text: "timed out"}}
	case searchFailed:
		text := canvas.Fit(errorPrefix+group.err.Error(), room)

		return []style.Segment{{Style: pal.Style(theme.Error, theme.Background, false), Text: text}}
	case searchOut:
		return []style.Segment{{Style: pal.Dim, Text: "not in search"}}
	default:
		return nil
	}
}
