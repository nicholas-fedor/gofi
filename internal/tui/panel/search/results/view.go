// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package results

import (
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// columns are the columns of the search results inside a panel.
type columns struct {
	// first is the column of names and titles.
	first int
	// second is the column of details, such as an album's artist and year.
	second int
	// end is the column right of the last text. It is the last inside cell, which the text leaves
	// free.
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
	// mark styles the favorite's mark in the one-cell gutter left of the title.
	mark canvas.Style
}

// RowZone is a result row of the Search view.
//
// A click selects the result and a double-click plays or opens it. The wheel scrolls the results.
type RowZone struct {
	// Row is the result the row shows.
	Row RowKey
}

// GroupZone is a group's header in the Search view, which a click scopes the search to.
type GroupZone struct {
	// Key is the Key of the group's source.
	Key string
}

// listBar names the scrollbar of the results in its [scrollbar.Zone].
type listBar struct{}

// Result layout, from the design boards.
const (
	// resultInset is the space between the panel's inside edge and the text.
	resultInset = 1
	// secondInset is how far left of the middle of the panel the details start.
	secondInset = 4
	// secondMax caps the width of details, which leaves the right of the row to a track's length.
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

// Draw draws the results inside the Search panel, scrolled to keep the cursor in view.
//
// The favorite albums and tracks are marked. One dim row shows below the groups once the search
// has found nothing. Each result is marked with its [RowZone] and each group's header with its
// [GroupZone]. The cursor row marks where its title shows, for the Add to playlist menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel, within its border.
//   - look: which matches are favorites, or nil for none.
//   - pal: the styles to draw with.
func (l *List) Draw(cv *canvas.Canvas, inside *layout.Rect, look view.Marks, pal *style.Palette) {
	rows := inside.Height
	lines, at := l.frame(rows)
	first := l.top(len(lines), at, rows)

	cols := columnsFor(inside)
	plain := itemStyles{primary: pal.Text, muted: pal.Muted, dim: pal.Dim, mark: pal.Accent}
	selected := itemStyles{primary: pal.CursorBold, muted: pal.CursorBold, dim: pal.CursorBold, mark: pal.Cursor}

	for i := 0; i < inside.Height && first+i < len(lines); i++ {
		row, line := inside.Row+i, &lines[first+i]

		if first+i == at {
			drawCursor(cv, inside, row, &cols, l, line, look, &selected)

			continue
		}

		markLine(cv, inside, row, l, line)

		switch line.what {
		case lineItem:
			drawItem(cv, row, &cols, l, line, &plain)
			drawMark(cv, row, &cols, l, line, look, &plain)
		case lineHeader:
			drawHeader(cv, row, &cols, l, &l.groups[line.group], pal)
		case lineLabel:
			drawLabel(cv, row, &cols, l, line, pal)
		default:
			// A blank line draws nothing.
		}
	}

	if row := inside.Row + len(lines) - first; l.nothingFound() && row < inside.Row+inside.Height {
		table.DrawNote(cv, cols.first, row, table.EmptyRow(noResultsCopy, pal).Note)
	}

	scrollbar.Draw(cv, &scrollbar.Bar{
		ID: listBar{}, Track: scrollbar.Column(inside), First: first, Visible: rows, Total: len(lines),
		Focused: !pal.Blurred,
	}, pal)
}

// Footer describes the rows that show in a panel rows lines tall, such as "1–21 of 74".
//
// It describes them only while one source is searched.
//
// Parameters:
//   - rows: how many lines fit inside the panel.
//
// Returns:
//   - string: the description, or "" when every source is searched or there are no rows.
func (l *List) Footer(rows int) string {
	if l.scope == "" {
		return ""
	}

	lines, at := l.frame(rows)
	first := l.top(len(lines), at, rows)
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

// drawCursor draws the match under the cursor in the selection colors across the panel, with its
// favorite's mark. It marks where its title shows, for the Add to playlist menu, under the row's
// own zone. That zone takes the clicks on the title.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - row: the canvas row of the line.
//   - cols: the columns of the results.
//   - list: the results the line belongs to.
//   - line: the line.
//   - look: which matches are favorites.
//   - selected: the styles of the cursor row.
func drawCursor(cv *canvas.Canvas, inside *layout.Rect, row int, cols *columns, list *List,
	line *resultLine, look view.Marks, selected *itemStyles,
) {
	table.MarkCursor(cv, cols.first, row)
	markLine(cv, inside, row, list, line)

	cv.Fill(inside.Col, row, inside.Width-1, 1, selected.primary)
	drawItem(cv, row, cols, list, line, selected)
	drawMark(cv, row, cols, list, line, look, selected)
}

// markLine marks a line of the results that takes clicks: a result, or a group's header.
//
// Parameters:
//   - cv: the canvas to mark.
//   - inside: the inside of the panel.
//   - row: the canvas row of the line.
//   - list: the results the line belongs to.
//   - line: the line.
func markLine(cv *canvas.Canvas, inside *layout.Rect, row int, list *List, line *resultLine) {
	key := list.groups[line.group].Source.Key

	switch line.what {
	case lineItem:
		pick := RowKey{Key: key, Kind: line.kind, Index: line.index}

		cv.MarkHover(inside.Col, row, inside.Width-1, 1, RowZone{Row: pick})
	case lineHeader:
		cv.MarkHover(inside.Col, row, inside.Width-1, 1, GroupZone{Key: key})
	case lineLabel, lineBlank:
		// Labels and blank lines take no clicks.
	default:
		// No other lines exist.
	}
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
//   - list: the results, whose scope decides whether the status offers to see all.
//   - group: the group.
//   - pal: the styles to draw with.
func drawHeader(cv *canvas.Canvas, row int, cols *columns, list *List, group *Group,
	pal *style.Palette,
) {
	name := pal.Style(theme.Text, theme.Background, true)
	if group.status == statusOut {
		name = pal.Dim
	}

	col := cols.first + cv.Text(cols.first, row, canvas.Fit(group.Source.Name, cols.firstWidth), name, -1)

	if group.status == statusDone {
		col += cv.Text(col, row, " "+format.Thousands(resultCount(&group.Results)), pal.Dim, -1)
	}

	lead := ""
	if list.scope == "" && resultCount(&group.Results) > 0 {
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
//   - list: the results the match belongs to.
//   - line: the match's line.
//   - look: which matches are favorites.
//   - styles: the styles of the row.
func drawMark(cv *canvas.Canvas, row int, cols *columns, list *List, line *resultLine,
	look view.Marks, styles *itemStyles,
) {
	if favorite(list, line, look) {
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
//   - list: the results the label belongs to.
//   - line: the label's line.
//   - pal: the styles to draw with.
func drawLabel(cv *canvas.Canvas, row int, cols *columns, list *List, line *resultLine,
	pal *style.Palette,
) {
	label := kindLabel(&list.groups[line.group], line.kind, list.kinds)
	col := cols.first + cv.Text(cols.first, row, label, pal.DimBold, -1)
	count := kindCount(&list.groups[line.group].Results, line.kind)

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
func statusSegments(group *Group, lead string, room int, pal *style.Palette) []style.Segment {
	switch group.status {
	case statusSearching:
		return []style.Segment{{Style: pal.Dim, Text: "searching…"}}
	case statusDone:
		took := style.Segment{Style: pal.Dim, Text: tookText(group.Took)}
		if lead == "" {
			return []style.Segment{took}
		}

		return []style.Segment{{Style: pal.Muted, Text: lead}, took}
	case statusTimedOut:
		return []style.Segment{{Style: pal.Style(theme.Warning, theme.Background, false), Text: "timed out"}}
	case statusFailed:
		text := canvas.Fit(errorPrefix+group.Err.Error(), room)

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
//   - list: the results the match belongs to.
//   - line: the match's line.
//   - look: which matches are favorites.
//
// Returns:
//   - bool: whether the match is a favorite album or track.
func favorite(list *List, line *resultLine, look view.Marks) bool {
	results := &list.groups[line.group].Results

	switch line.kind {
	case kindAlbum:
		return look != nil && look.Album(&results.Albums[line.index])
	case kindTrack:
		return look != nil && look.Track(&results.Tracks[line.index])
	case kindArtist, kindPlaylist:
		return false
	default:
		return false
	}
}
