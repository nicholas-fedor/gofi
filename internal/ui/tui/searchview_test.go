// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Expected panels.
const (
	// boardPanel is rows 2 to 18 of the 80x24 search board, the Search panel, as
	// testdata/design/search-80x24.txt holds them.
	boardPanel = `╭─ Search 43 results · 2 of 3 sources ─────────────────────────────────────────╮
│ Local 43 ───────────────────────────────────────────────── see all › · 18 ms │
│ ARTISTS 1                                                                    │
│ Boards of Canada                  6 albums                                   │
│ ALBUMS 6                                                                     │
│ Music Has the Right to Children   Boards of Canada · 1998                    │
│ Geogaddi                          Boards of Canada · 2002                    │
│ Tomorrow’s Harvest                Boards of Canada · 2013                    │
│ TRACKS 36                                                                    │
│ Roygbiv                           Music Has the Right to Childr…        2:31 │
│ Dayvan Cowboy                     Trans Canada Highway                  5:00 │
│ Olson                             Music Has the Right to Childr…        1:31 │
│                                                                              │
│ Jellyfin ─────────────────────────────────────────────────── error: HTTP 500 │
│ Navidrome ─────────────────────────────────────────────────────── searching… │
│ Plex ───────────────────────────────────────────────────────── not in search │
╰──────────────────────────────────────────────────────────────────────────────╯`

	// singlePanel is the Search panel at 80x17 with the search scoped to Navidrome, following
	// the single-source board at 120x36: no see all, blank lines between kinds, and the visible
	// rows in the bottom border.
	singlePanel = `╭─ Search 16 results · 1 of 1 source ──────────────────────────────────────────╮
│ Navidrome 16 ───────────────────────────────────────────────────────── 41 ms │
│ ARTISTS 1                                                                    │
│ Boards of Canada                  9 albums                                   │
│                                                                              │
│ ALBUMS 3                                                                     │
│ Music Has the Right to Children   Boards of Canada · 1998                    │
│ Geogaddi                          Boards of Canada · 2002                    │
│ Tomorrow’s Harvest                Boards of Canada · 2013                    │
│                                                                              │
│ TRACKS 12                                                                    │
│ Roygbiv                           Music Has the Right to Childr…        2:31 │
│ Dayvan Cowboy                     Trans Canada Highway                  5:00 │
│ Olson                             Music Has the Right to Childr…        1:31 │
│ Reach for the Dead                Tomorrow’s Harvest                    4:48 │
│ Kid for Today                     In a Beautiful Place Out in t…        6:44 │
╰────────────────────────────────────────────────────────────────── 1–9 of 16 ─╯`
)

// sgrOf returns the escape sequence the canvas starts a run of style with.
func sgrOf(paint canvas.Style) string {
	out := canvas.New(1, 1, paint).Render()

	return out[:strings.Index(out, " ")]
}

// styleOf returns the escape sequence of the style run that text is drawn in, on one rendered
// row.
func styleOf(t *testing.T, row, text string) string {
	t.Helper()

	at := strings.Index(row, text)
	require.GreaterOrEqual(t, at, 0, "the row holds %q", text)

	start := strings.LastIndex(row[:at], "\x1b[")
	require.GreaterOrEqual(t, start, 0)

	return row[start : start+strings.Index(row[start:], "m")+1]
}

// drawn draws s in a panel of the given size and returns the canvas.
func drawn(t *testing.T, s *searchState, width, height int) *canvas.Canvas {
	t.Helper()

	pal := gofiPalette(t)
	cv := canvas.New(width, height, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: width, Height: height}

	drawSearch(cv, &area, s, &favoriteMarks{}, pal)

	return cv
}

// TestDrawSearchMatchesBoard covers the Search panel reproducing the 80x24 board below its tab
// strip: the title and counts, the Local group cut to fit with its kinds sharing the rows, the
// selection bar across both columns, and the headers of the failed, searching and out of
// search groups, each in its token's color.
func TestDrawSearchMatchesBoard(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	s := boardState(t, 15)

	// The board highlights the first album.
	s.move("down")

	cv := canvas.New(80, 24, pal.Base)
	area := layout.Rect{Col: 0, Row: 2, Width: 80, Height: 17}
	drawSearch(cv, &area, s, &favoriteMarks{}, pal)

	plain := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, boardPanel, strings.Join(plain[2:19], "\n"))

	rendered := strings.Split(cv.Render(), "\n")

	assert.Contains(t, rendered[7], sgrOf(pal.CursorBold)+" Music Has the Right to Children   Boards of Canada · 1998"+
		strings.Repeat(" ", 19)+sgrOf(pal.Base)+" ", "the bar runs to the last inside cell but one")

	// tests lists text on the board and the style it is drawn in.
	tests := []struct {
		// text is the text.
		text string
		// style is its style.
		style canvas.Style
		// row is the canvas row.
		row int
	}{
		{row: 2, text: "Search", style: pal.AccentBold},
		{row: 2, text: "43 results", style: pal.Dim},
		{row: 3, text: "Local", style: pal.Title},
		{row: 3, text: " 43", style: pal.Dim},
		{row: 3, text: "───", style: pal.Border},
		{row: 3, text: "see all ›", style: pal.Muted},
		{row: 3, text: "18 ms", style: pal.Dim},
		{row: 4, text: "ARTISTS", style: pal.DimBold},
		{row: 5, text: "Boards of Canada", style: pal.Text},
		{row: 5, text: "6 albums", style: pal.Dim},
		{row: 8, text: "Boards of Canada · 2002", style: pal.Muted},
		{row: 11, text: "Music Has the Right", style: pal.Muted},
		{row: 11, text: "2:31", style: pal.Dim},
		{row: 15, text: "Jellyfin", style: pal.Title},
		{row: 15, text: "error: HTTP 500", style: pal.Style(theme.Error, theme.Background, false)},
		{row: 16, text: "searching…", style: pal.Dim},
		{row: 17, text: "Plex", style: pal.Dim},
		{row: 17, text: "not in search", style: pal.Dim},
	}

	for _, tt := range tests {
		assert.Equal(t, sgrOf(tt.style), styleOf(t, rendered[tt.row], tt.text), "%q on row %d", tt.text, tt.row)
	}
}

// TestDrawSearchSingleSource covers a search scoped to one source: every kind shows with blank
// lines between them, the header offers no see all, the bottom border tells the visible rows,
// and the results scroll to keep the cursor in view.
func TestDrawSearchSingleSource(t *testing.T) {
	t.Parallel()

	s := singleState(t, 15)

	assert.Equal(t, singlePanel, drawn(t, s, 80, 17).Plain())

	s.move("end")

	plain := strings.Split(drawn(t, s, 80, 17).Plain(), "\n")
	assert.Equal(t, "│ Tomorrow’s Harvest                Boards of Canada · 2013                    │", plain[1])
	assert.Equal(t, "│ TRACKS 12                                                                    │", plain[3])
	assert.Equal(t, "│ Track 12                          Music Has the Right to Childr…        4:00 │", plain[15])
	assert.Equal(t, "╰───────────────────────────────────────────────────────────────── 4–16 of 16 ─╯", plain[16])
}

// TestDrawSearchEmpty covers the panel before a query: the title alone and no rows.
func TestDrawSearchEmpty(t *testing.T) {
	t.Parallel()

	s := newSearchState(t.Context(), idleMembers(t))
	plain := strings.Split(drawn(t, s, 80, 5).Plain(), "\n")

	assert.Equal(t, "╭─ Search ─────────────────────────────────────────────────────────────────────╮", plain[0])
	assert.Equal(t, "│"+strings.Repeat(" ", 78)+"│", plain[1])
}

// TestDrawSearchNothingFound covers a search every source has answered without a match: one row
// in text-dim below the groups says so, while a search still waiting on a source shows none.
func TestDrawSearchNothingFound(t *testing.T) {
	t.Parallel()

	s := newSearchState(t.Context(), idleMembers(t))
	s.resize(10)
	require.NotNil(t, s.setQuery("nothing here"))

	answers := answersOf(t, s.tick(searchTickMsg{gen: s.gen}))
	require.Len(t, answers, 3)

	for i := range answers[:2] {
		answers[i].answer = search.Answer{Results: sources.Results{}, Took: time.Millisecond}
		s.answer(&answers[i])
	}

	assert.NotContains(t, drawn(t, s, 80, 12).Plain(), noResultsCopy, "a source is still searching")

	answers[2].answer = search.Answer{Err: errHTTP500, Took: time.Millisecond}
	s.answer(&answers[2])

	cv := drawn(t, s, 80, 12)
	plain := strings.Split(cv.Plain(), "\n")
	row := slices.IndexFunc(plain, func(line string) bool { return strings.Contains(line, noResultsCopy) })
	require.Positive(t, row, cv.Plain())
	assert.True(t, strings.HasPrefix(plain[row], "│ "+noResultsCopy+" "), plain[row])
	assert.Equal(t, gofiPalette(t).Style(theme.TextDim, theme.Background, false), cv.StyleAt(2, row), "the row is dim")
	assert.Contains(t, plain[row-1], "not in search", "it sits below the last group")
}

// TestColumnsFor covers the result columns at the 80x24 board's panel and at the 120x36
// board's, whose details start at columns 36 and 68.
func TestColumnsFor(t *testing.T) {
	t.Parallel()

	assert.Equal(t, searchColumns{first: 2, second: 36, end: 78, firstWidth: 32, secondWidth: 30},
		columnsFor(&layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15}))
	assert.Equal(t, searchColumns{first: 26, second: 68, end: 118, firstWidth: 40, secondWidth: 30},
		columnsFor(&layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27}))
}

// TestStatusSegments covers the status at the right of each kind of group header, in its
// token's color, with a long error cut to its room.
func TestStatusSegments(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	warning := pal.Style(theme.Warning, theme.Background, false)
	failure := pal.Style(theme.Error, theme.Background, false)

	// tests lists each group and the status it shows.
	tests := []struct {
		// name names the case.
		name string
		// lead is the text before a finished search's time.
		lead string
		// want is the status.
		want []style.Segment
		// group is the group.
		group searchGroup
		// room is the room for an error.
		room int
	}{
		{
			name: "searching", group: searchGroup{status: searchSearching}, room: 40,
			want: []style.Segment{{Style: pal.Dim, Text: "searching…"}},
		},
		{
			name: "done with see all", group: searchGroup{status: searchDone, took: 18 * time.Millisecond},
			lead: seeAll, room: 40,
			want: []style.Segment{{Style: pal.Muted, Text: "see all › · "}, {Style: pal.Dim, Text: "18 ms"}},
		},
		{
			name: "done on its own", group: searchGroup{status: searchDone, took: 41 * time.Millisecond}, room: 40,
			want: []style.Segment{{Style: pal.Dim, Text: "41 ms"}},
		},
		{
			name: "timed out", group: searchGroup{status: searchTimedOut, err: search.ErrTimedOut}, room: 40,
			want: []style.Segment{{Style: warning, Text: "timed out"}},
		},
		{
			name: "failed", group: searchGroup{status: searchFailed, err: errHTTP500}, room: 40,
			want: []style.Segment{{Style: failure, Text: "error: HTTP 500"}},
		},
		{
			name: "failed with little room", group: searchGroup{status: searchFailed, err: errHTTP500}, room: 10,
			want: []style.Segment{{Style: failure, Text: "error: HT…"}},
		},
		{
			name: "not in search", group: searchGroup{status: searchOut}, room: 40,
			want: []style.Segment{{Style: pal.Dim, Text: "not in search"}},
		},
		{name: "unknown", group: searchGroup{status: 0}, room: 40, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, statusSegments(&tt.group, tt.lead, tt.room, pal))
		})
	}
}
