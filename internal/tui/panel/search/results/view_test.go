// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package results

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// fakeMarks calls an album or a track a favorite as its predicates say, and no artist or queue
// entry.
type fakeMarks struct {
	// album tells the favorite albums.
	album func(album *catalog.Album) bool
	// track tells the favorite tracks.
	track func(track *catalog.Track) bool
}

// fakeMarks implements [view.Marks].
var _ view.Marks = fakeMarks{album: nil, track: nil}

// Album reports what the album predicate says.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - bool: whether it is a favorite.
func (f fakeMarks) Album(album *catalog.Album) bool { return f.album(album) }

// Artist reports that no artist is a favorite.
//
// Returns:
//   - bool: always false.
func (fakeMarks) Artist(*catalog.Artist) bool { return false }

// Track reports what the track predicate says.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether it is a favorite.
func (f fakeMarks) Track(track *catalog.Track) bool { return f.track(track) }

// Queued reports that no queue entry is a favorite.
//
// Returns:
//   - bool: always false.
func (fakeMarks) Queued(*queue.Item) bool { return false }

// Expected panels.
const (
	// boardPanel is the Search panel, rows 2 to 18 of the 80x24 search board.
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

	// singlePanel is the Search panel at 80x17 with the search scoped to Navidrome, following the
	// single-source board at 120x36. It has no see all, blank lines between kinds, and the visible
	// rows in the bottom border.
	singlePanel = `╭─ Search 16 results · 1 of 1 source ──────────────────────────────────────────╮
│ Navidrome 16 ───────────────────────────────────────────────────────── 41 ms▐│
│ ARTISTS 1                                                                   ▐│
│ Boards of Canada                  9 albums                                  ▐│
│                                                                             ▐│
│ ALBUMS 3                                                                    ▐│
│ Music Has the Right to Children   Boards of Canada · 1998                   ▐│
│ Geogaddi                          Boards of Canada · 2002                   ▐│
│ Tomorrow’s Harvest                Boards of Canada · 2013                   ▐│
│                                                                             ▐│
│ TRACKS 12                                                                   ▐│
│ Roygbiv                           Music Has the Right to Childr…        2:31▐│
│ Dayvan Cowboy                     Trans Canada Highway                  5:00▐│
│ Olson                             Music Has the Right to Childr…        1:31▐│
│ Reach for the Dead                Tomorrow’s Harvest                    4:48▐│
│ Kid for Today                     In a Beautiful Place Out in t…        6:44▐│
╰────────────────────────────────────────────────────────────────── 1–9 of 16 ─╯`
)

// styleOf returns the escape sequence of the style run that text is drawn in, on one rendered row.
//
// Parameters:
//   - t: the test.
//   - row: the rendered row.
//   - text: the text to find in it.
//
// Returns:
//   - string: the escape sequence.
func styleOf(t *testing.T, row, text string) string {
	t.Helper()

	at := strings.Index(row, text)
	require.GreaterOrEqual(t, at, 0, "the row holds %q", text)

	start := strings.LastIndex(row[:at], "\x1b[")
	require.GreaterOrEqual(t, start, 0)

	return row[start : start+strings.Index(row[start:], "m")+1]
}

// drawn draws a list of results in a Search panel that fills a canvas of a width and a height, and
// returns the canvas.
//
// Parameters:
//   - t: the test.
//   - l: the list.
//   - width: the canvas's width in cells.
//   - height: the canvas's height in cells.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func drawn(t *testing.T, l *List, width, height int) *canvas.Canvas {
	t.Helper()

	cv := canvas.New(width, height, designtest.Palette(t).Base)
	drawPanel(t, cv, l, &layout.Rect{Col: 0, Row: 0, Width: width, Height: height}, nil)

	return cv
}

// drawPanel draws l in a Search panel over area, with the counts in its title and the rows that
// show in its bottom border. The marks call the favorites, or call none when nil.
//
// Parameters:
//   - t: the test.
//   - cv: the canvas.
//   - l: the list.
//   - area: the panel's area.
//   - look: marks the favorites, or is nil.
func drawPanel(t *testing.T, cv *canvas.Canvas, l *List, area *layout.Rect, look view.Marks) {
	t.Helper()

	pal := designtest.Palette(t)
	inside := style.DrawPanel(cv, area, &style.Panel{
		Title: "Search", Count: l.Counts(), Picked: "", Footer: l.Footer(area.Height - style.BorderCells), Toolbar: nil,
		Menus: nil, Background: theme.Background, CountCells: 0, Dashes: 0, Focused: true,
	}, pal)

	l.Draw(cv, &inside, look, pal)
}

// TestDrawSearchMatchesBoard covers the Search panel reproducing the 80x24 board below its tab
// strip:
//   - the title and counts.
//   - the Local group cut to fit with its kinds sharing the rows.
//   - the selection bar across both columns.
//   - the headers of the failed, searching, and out of search groups, each in its token's color.
func TestDrawSearchMatchesBoard(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	l := boardList(t, 15)

	// The board highlights the first album.
	l.Move("down")

	cv := canvas.New(80, 24, pal.Base)
	drawPanel(t, cv, l, &layout.Rect{Col: 0, Row: 2, Width: 80, Height: 17}, nil)

	plain := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, boardPanel, strings.Join(plain[2:19], "\n"))

	rendered := strings.Split(cv.Render(), "\n")

	assert.Contains(t, rendered[7], designtest.SGR(pal.CursorBold)+" Music Has the Right to Children   Boards of Canada · 1998"+
		strings.Repeat(" ", 19)+designtest.SGR(pal.Base)+" ", "the bar runs to the last inside cell but one")

	// tests lists text on the board and the style it is drawn in.
	tests := []struct {
		// text is what the board shows.
		text string
		// style is what the text is drawn in.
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
		assert.Equal(t, designtest.SGR(tt.style), styleOf(t, rendered[tt.row], tt.text), "%q on row %d", tt.text, tt.row)
	}
}

// TestDrawSearchSingleSource covers a search scoped to one source.
//
// Every kind shows with blank lines between them, and the header offers no see all. The bottom
// border tells the visible rows, the results scroll to keep the cursor in view, and the scrollbar
// shows in the last column.
func TestDrawSearchSingleSource(t *testing.T) {
	t.Parallel()

	l := singleList(t, 15)

	assert.Equal(t, singlePanel, drawn(t, l, 80, 17).Plain())

	l.Move("end")

	plain := strings.Split(drawn(t, l, 80, 17).Plain(), "\n")
	assert.Equal(t, "│ Tomorrow’s Harvest                Boards of Canada · 2013                   ▐│", plain[1])
	assert.Equal(t, "│ TRACKS 12                                                                   ▐│", plain[3])
	assert.Equal(t, "│ Track 12                          Music Has the Right to Childr…        4:00▐│", plain[15])
	assert.Equal(t, "╰───────────────────────────────────────────────────────────────── 4–16 of 16 ─╯", plain[16])
}

// TestDrawSearchEmpty covers the panel before a query, which has the title alone and no rows.
func TestDrawSearchEmpty(t *testing.T) {
	t.Parallel()

	l := New(available, drivers)
	plain := strings.Split(drawn(t, l, 80, 5).Plain(), "\n")

	assert.Equal(t, "╭─ Search ─────────────────────────────────────────────────────────────────────╮", plain[0])
	assert.Equal(t, "│"+strings.Repeat(" ", 78)+"│", plain[1])
}

// TestDrawSearchNothingFound covers a search every source has answered without a match, which says
// so on one row in text-dim below the groups, while a search still waiting on a source shows none.
func TestDrawSearchNothingFound(t *testing.T) {
	t.Parallel()

	l := restarted(t, 10, "", library.IdleSearchMembers(t))

	for _, key := range []string{source.LocalKey, "jellyfin:2"} {
		require.True(t, l.Answer(key, &search.Answer{Results: catalog.Results{}, Took: time.Millisecond}))
	}

	assert.NotContains(t, drawn(t, l, 80, 12).Plain(), noResultsCopy, "a source is still searching")

	require.True(t, l.Answer(library.SearchNavidromeKey, &search.Answer{Err: library.ErrHTTP500, Took: time.Millisecond}))

	cv := drawn(t, l, 80, 12)
	plain := strings.Split(cv.Plain(), "\n")
	row := slices.IndexFunc(plain, func(line string) bool { return strings.Contains(line, noResultsCopy) })
	require.Positive(t, row, cv.Plain())
	assert.True(t, strings.HasPrefix(plain[row], "│ "+noResultsCopy+" "), plain[row])
	assert.Equal(t, designtest.Palette(t).Style(theme.TextDim, theme.Background, false), cv.StyleAt(2, row), "the row is dim")
	assert.Contains(t, plain[row-1], "not in search", "it sits below the last group")
}

// TestColumnsFor covers the result columns at the 80x24 board's panel and at the 120x36
// board's, whose details start at columns 36 and 68.
func TestColumnsFor(t *testing.T) {
	t.Parallel()

	assert.Equal(t, columns{first: 2, second: 36, end: 78, firstWidth: 32, secondWidth: 30},
		columnsFor(&layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15}))
	assert.Equal(t, columns{first: 26, second: 68, end: 118, firstWidth: 40, secondWidth: 30},
		columnsFor(&layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27}))
}

// TestStatusSegments covers the status at the right of each kind of group header, in its token's
// color, with a long error cut to its room.
func TestStatusSegments(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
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
		// group is one source's part of the results.
		group Group
		// room is the room for an error.
		room int
	}{
		{
			name: "searching", group: Group{status: statusSearching}, room: 40,
			want: []style.Segment{{Style: pal.Dim, Text: "searching…"}},
		},
		{
			name: "done with see all", group: Group{status: statusDone, Took: 18 * time.Millisecond},
			lead: seeAll, room: 40,
			want: []style.Segment{{Style: pal.Muted, Text: "see all › · "}, {Style: pal.Dim, Text: "18 ms"}},
		},
		{
			name: "done on its own", group: Group{status: statusDone, Took: 41 * time.Millisecond}, room: 40,
			want: []style.Segment{{Style: pal.Dim, Text: "41 ms"}},
		},
		{
			name: "timed out", group: Group{status: statusTimedOut, Err: library.TimedOut(t.Context()).Err}, room: 40,
			want: []style.Segment{{Style: warning, Text: "timed out"}},
		},
		{
			name: "failed", group: Group{status: statusFailed, Err: library.ErrHTTP500}, room: 40,
			want: []style.Segment{{Style: failure, Text: "error: HTTP 500"}},
		},
		{
			name: "failed with little room", group: Group{status: statusFailed, Err: library.ErrHTTP500}, room: 10,
			want: []style.Segment{{Style: failure, Text: "error: HT…"}},
		},
		{
			name: "not in search", group: Group{status: statusOut}, room: 40,
			want: []style.Segment{{Style: pal.Dim, Text: "not in search"}},
		},
		{name: "unknown", group: Group{status: 0}, room: 40, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, statusSegments(&tt.group, tt.lead, tt.room, pal))
		})
	}
}

// TestFavorite covers the marks of the results. An album or a track the marks call a favorite has
// one. Without marks, nothing has one, and an artist or a playlist never does.
func TestFavorite(t *testing.T) {
	t.Parallel()

	l := boardList(t, 0)
	group := slices.IndexFunc(l.groups, func(group Group) bool { return group.Source.Key == source.LocalKey })
	require.GreaterOrEqual(t, group, 0)

	yes := fakeMarks{album: func(*catalog.Album) bool { return true }, track: func(*catalog.Track) bool { return true }}

	for _, kind := range []resultKind{kindAlbum, kindTrack} {
		line := resultLine{group: group, index: 0, what: lineItem, kind: kind}
		assert.True(t, favorite(l, &line, yes), "kind %d", kind)
		assert.False(t, favorite(l, &line, nil), "kind %d with no predicate", kind)
	}

	for _, kind := range []resultKind{kindArtist, kindPlaylist} {
		line := resultLine{group: group, index: 0, what: lineItem, kind: kind}
		assert.False(t, favorite(l, &line, yes), "kind %d", kind)
	}
}

// TestDrawMarks covers the mark in the one-cell gutter left of each title the marks call a
// favorite, and none on the other rows.
func TestDrawMarks(t *testing.T) {
	t.Parallel()

	l := boardList(t, 15)
	pal := designtest.Palette(t)
	cv := canvas.New(80, 17, pal.Base)

	marks := fakeMarks{
		album: func(album *catalog.Album) bool { return album.Title == "Geogaddi" },
		track: func(*catalog.Track) bool { return false },
	}
	drawPanel(t, cv, l, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 17}, marks)

	for line := range strings.SplitSeq(cv.Plain(), "\n") {
		cells := []rune(line)
		if !strings.HasPrefix(line, "│") {
			continue
		}

		if strings.HasPrefix(string(cells[2:]), "Geogaddi") {
			assert.Equal(t, style.GlyphFavorite, string(cells[1]), "the favorite album is marked")
		} else {
			assert.Equal(t, " ", string(cells[1]), line)
		}
	}
}
