// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// columns are the columns of the search results inside a panel.
type columns struct {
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

// Look is what the Search panel draws with beside its own state: which matches are favorites.
type Look struct {
	// Album reports whether an album is a favorite, or is nil when none is.
	Album func(album *sources.Album) bool
	// Track reports whether a track is a favorite, or is nil when none is.
	Track func(track *sources.Track) bool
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
	// Title is the panel name.
	Title = "Search"
	// resultInset is the space between the panel's inside edge and the text.
	resultInset = 1
	// secondInset is how far left of the middle of the panel the details start.
	secondInset = 4
	// secondMax caps the width of details, so a track's length keeps to the right.
	secondMax = 30
	// lengthRoom is the room kept right of a track's album for its length.
	lengthRoom = 8
	// ruleGap is the space either side of a header's rule.
	ruleGap = 1
	// seeAll leads a group's status when its source can show more matches on its own.
	seeAll = "see all › · "
	// errorPrefix leads the status of a group whose search failed.
	errorPrefix = "error: "
	// noResultsCopy is the row below the groups of a search that found nothing. No board shows
	// it.
	noResultsCopy = "No results"
)

// Draw draws the Search panel: its title and counts, and the results of every group, the
// favorite albums and tracks marked, with one dim row below the groups once the search has found
// nothing. A click on a result selects it and a double-click plays or opens it, and a click on a
// group's header searches its source alone, or every source again while one is searched. The
// cursor row marks where its title shows, for the Add to playlist menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - state: the search to show.
//   - look: which matches are favorites.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, area *layout.Rect, state *State, look *Look, pal *style.Palette) {
	rows := area.Height - style.BorderCells
	lines, at := state.frame(rows)
	first := scrollTo(state.offset, at, rows, len(lines))

	inside := style.DrawPanel(cv, area, &style.Panel{
		Title:      Title,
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
			drawCursor(cv, &inside, row, &cols, state, line, look, &selected)

			continue
		}

		markLine(cv, &inside, row, state, line)

		switch line.what {
		case lineItem:
			drawItem(cv, row, &cols, state, line, &plain)
			drawMark(cv, row, &cols, state, line, look, &plain)
		case lineHeader:
			drawHeader(cv, row, &cols, state, &state.groups[line.group], pal)
		case lineLabel:
			drawLabel(cv, row, &cols, state, line, pal)
		default:
			// Blank lines stay empty.
		}
	}

	if row := inside.Row + len(lines) - first; state.nothingFound() && row < inside.Row+inside.Height {
		table.DrawNote(cv, cols.first, row, table.EmptyRow(noResultsCopy, pal).Note)
	}
}

// drawCursor draws the match under the cursor in the selection colors across the panel,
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
//   - look: which matches are favorites.
//   - selected: the styles of the cursor row.
func drawCursor(cv *canvas.Canvas, inside *layout.Rect, row int, cols *columns, state *State,
	line *resultLine, look *Look, selected *itemStyles,
) {
	table.MarkCursor(cv, cols.first, row)
	markLine(cv, inside, row, state, line)

	cv.Fill(inside.Col, row, inside.Width-1, 1, selected.primary)
	drawItem(cv, row, cols, state, line, selected)
	drawMark(cv, row, cols, state, line, look, selected)
}

// markLine marks a line of the results that takes clicks: a result, or a group's header.
//
// Parameters:
//   - cv: the canvas to mark.
//   - inside: the inside of the panel.
//   - row: the canvas row of the line.
//   - state: the search the line belongs to.
//   - line: the line.
func markLine(cv *canvas.Canvas, inside *layout.Rect, row int, state *State, line *resultLine) {
	key := state.groups[line.group].source.Key

	switch line.what {
	case lineItem:
		pick := rowKey{key: key, kind: line.kind, index: line.index}

		cv.Mark(inside.Col, row, inside.Width-1, 1, RowZone{row: pick})
	case lineHeader:
		cv.Mark(inside.Col, row, inside.Width-1, 1, GroupZone{Key: key})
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
func (s *State) footer(lines []resultLine, first, rows int) string {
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
//   - columns: the columns.
func columnsFor(inside *layout.Rect) columns {
	first := inside.Col + resultInset
	second := inside.Col + inside.Width/2 - secondInset
	end := inside.Col + inside.Width - 1

	return columns{
		first:       first,
		second:      second,
		end:         end,
		firstWidth:  second - layout.Margin - first,
		secondWidth: min(end-lengthRoom-second, secondMax),
	}
}

// drawHeader draws a group's header: the source's name and count, a rule and the status
// at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row.
//   - cols: the columns of the results.
//   - state: the search, which decides whether the status offers to see all.
//   - group: the group.
//   - pal: the styles to draw with.
func drawHeader(cv *canvas.Canvas, row int, cols *columns, state *State, group *sourceGroup,
	pal *style.Palette,
) {
	name := pal.Style(theme.Text, theme.Background, true)
	if group.status == statusOut {
		name = pal.Dim
	}

	col := cols.first + cv.Text(cols.first, row, canvas.Fit(group.source.Name, cols.firstWidth), name, -1)

	if group.status == statusDone {
		col += cv.Text(col, row, " "+format.Thousands(resultCount(&group.results)), pal.Dim, -1)
	}

	lead := ""
	if state.scope == "" && resultCount(&group.results) > 0 {
		lead = seeAll
	}

	status := statusSegments(group, lead, cols.end-col-2*ruleGap-1, pal)

	start := cols.end
	for _, seg := range status {
		start -= canvas.Width(seg.Text)
	}

	style.DrawRule(cv, col+ruleGap, row, start-ruleGap-col-ruleGap, pal.Border)

	for _, seg := range status {
		start += cv.Text(start, row, seg.Text, seg.Style, -1)
	}
}

// drawMark draws the favorite's mark in the one-cell gutter left of a match's title, on a
// favorite album or track.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row.
//   - cols: the columns of the results.
//   - state: the search the match belongs to.
//   - line: the match's line.
//   - look: which matches are favorites.
//   - styles: the styles of the row.
func drawMark(cv *canvas.Canvas, row int, cols *columns, state *State, line *resultLine,
	look *Look, styles *itemStyles,
) {
	if favorite(state, line, look) {
		cv.Text(cols.first-resultInset, row, style.GlyphFavorite, styles.mark, 1)
	}
}

// drawLabel draws the label of a kind of match and how many matches of it the group
// found, such as "ARTISTS 1", or "VIDEOS 10" for a YouTube group's tracks.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row.
//   - cols: the columns of the results.
//   - state: the search the label belongs to.
//   - line: the label's line.
//   - pal: the styles to draw with.
func drawLabel(cv *canvas.Canvas, row int, cols *columns, state *State, line *resultLine,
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
func statusSegments(group *sourceGroup, lead string, room int, pal *style.Palette) []style.Segment {
	switch group.status {
	case statusSearching:
		return []style.Segment{{Style: pal.Dim, Text: "searching…"}}
	case statusDone:
		took := style.Segment{Style: pal.Dim, Text: tookText(group.took)}
		if lead == "" {
			return []style.Segment{took}
		}

		return []style.Segment{{Style: pal.Muted, Text: lead}, took}
	case statusTimedOut:
		return []style.Segment{{Style: pal.Style(theme.Warning, theme.Background, false), Text: "timed out"}}
	case statusFailed:
		text := canvas.Fit(errorPrefix+group.err.Error(), room)

		return []style.Segment{{Style: pal.Style(theme.Error, theme.Background, false), Text: text}}
	case statusOut:
		return []style.Segment{{Style: pal.Dim, Text: "not in search"}}
	default:
		return nil
	}
}

// favorite reports whether a match is a favorite the view marks: an album or a track, as the
// look's predicates answer.
//
// Parameters:
//   - state: the search the match belongs to.
//   - line: the match's line.
//   - look: which matches are favorites.
//
// Returns:
//   - bool: whether the match is a favorite album or track.
func favorite(state *State, line *resultLine, look *Look) bool {
	results := &state.groups[line.group].results

	switch line.kind {
	case kindAlbum:
		return look.Album != nil && look.Album(&results.Albums[line.index])
	case kindTrack:
		return look.Track != nil && look.Track(&results.Tracks[line.index])
	case kindArtist, kindPlaylist:
		return false
	default:
		return false
	}
}
