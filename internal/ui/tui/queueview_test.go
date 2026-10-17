// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// queueBoardTrack is a queue entry as the Queue board lists it.
type queueBoardTrack struct {
	// title is the track title.
	title string
	// artist is the track artist.
	artist string
	// album is the album name.
	album string
	// length is the track length.
	length time.Duration
}

// Queue board geometry.
const (
	// queueBoardPlaying is the position of Dissolved Girl, the entry the board plays.
	queueBoardPlaying = 5
	// queueBoardCursor is the position of Black Milk, the entry the board highlights.
	queueBoardCursor = 7
	// queueBoardFirstID is the ID of the first entry. IDs differ from positions, so a test
	// catches one used for the other.
	queueBoardFirstID = 101
)

// queueBoardFile returns the path of the Queue board's frame.
func queueBoardFile() string {
	return filepath.Join("testdata", "design", "queue-120x36.txt")
}

// queueBoardArea returns where the Queue panel sits on the 120x36 board, border included.
func queueBoardArea() layout.Rect {
	return layout.Rect{Col: 24, Row: 1, Width: 96, Height: 29}
}

// queueBoardState returns the playback state the Queue board shows: eleven Mezzanine tracks,
// three from Dummy and four from Moon Safari, all from the Navidrome server the Now playing
// panel names, with Dissolved Girl playing and repeat all on.
func queueBoardState() playback.State {
	// tracks lists the board's entries in play order.
	tracks := []queueBoardTrack{
		{"Angel", "Massive Attack", "Mezzanine", mmss(6, 18)},
		{"Risingson", "Massive Attack", "Mezzanine", mmss(4, 58)},
		{"Teardrop", "Massive Attack", "Mezzanine", mmss(5, 29)},
		{"Inertia Creeps", "Massive Attack", "Mezzanine", mmss(5, 56)},
		{"Exchange", "Massive Attack", "Mezzanine", mmss(4, 11)},
		{"Dissolved Girl", "Massive Attack", "Mezzanine", mmss(6, 5)},
		{"Man Next Door", "Massive Attack", "Mezzanine", mmss(5, 55)},
		{"Black Milk", "Massive Attack", "Mezzanine", mmss(6, 20)},
		{"Mezzanine", "Massive Attack", "Mezzanine", mmss(5, 54)},
		{"Group Four", "Massive Attack", "Mezzanine", mmss(8, 13)},
		{"(Exchange)", "Massive Attack", "Mezzanine", mmss(4, 12)},
		{"Glory Box", "Portishead", "Dummy", mmss(5, 6)},
		{"Roads", "Portishead", "Dummy", mmss(5, 5)},
		{"Sour Times", "Portishead", "Dummy", mmss(4, 11)},
		{"La femme d’argent", "Air", "Moon Safari", mmss(7, 11)},
		{"Sexy Boy", "Air", "Moon Safari", mmss(4, 58)},
		{"Kelly Watch the Stars", "Air", "Moon Safari", mmss(3, 44)},
		{"All I Need", "Air", "Moon Safari", mmss(4, 28)},
	}

	queue := make([]playback.Entry, 0, len(tracks))
	for i, track := range tracks {
		queue = append(queue, playback.Entry{ID: uint64(queueBoardFirstID + i), Item: playback.Item{
			Source:   boardServerKey,
			Ref:      "song-" + strconv.Itoa(i+1),
			Title:    track.title,
			Artist:   track.artist,
			Album:    track.album,
			Year:     1998,
			Duration: track.length,
		}})
	}

	return playback.State{
		Queue:    queue,
		Current:  uint64(queueBoardFirstID + queueBoardPlaying),
		Position: mmss(2, 7),
		Duration: mmss(6, 5),
		Volume:   0.72,
		Status:   playback.StatusPlaying,
		Repeat:   playback.RepeatAll,
	}
}

// queueBoardMarks returns the marks of the Queue board: Black Milk, Glory Box and Kelly Watch
// the Stars are favorites.
//
// Parameters:
//   - st: the board's playback state.
//
// Returns:
//   - *favoriteMarks: the marks.
func queueBoardMarks(st *playback.State) *favoriteMarks {
	marks := &favoriteMarks{
		known: nil, asked: nil, gen: 0,
		playing: playingMark{source: "", ref: "", gen: 0, asking: false, favorite: false},
	}

	for _, entry := range st.Queue {
		if slices.Contains([]string{"Black Milk", "Glory Box", "Kelly Watch the Stars"}, entry.Item.Title) {
			marks.set(trackMark(entry.Item.Source, entry.Item.Ref), true)
		}
	}

	return marks
}

// boardQueueState returns the Queue view state the board shows: opened on the playing entry,
// then moved down twice to Black Milk.
//
// Parameters:
//   - st: the board's playback state.
//   - height: the panel height, border included.
//
// Returns:
//   - *queueState: the state.
func boardQueueState(st *playback.State, height int) *queueState {
	state := newQueueState(nil, nil)
	state.resize(height)
	state.open(st)

	for range queueBoardCursor - queueBoardPlaying {
		state.move(st, "down")
	}

	return state
}

// drawnQueue draws the Queue panel into area on a canvas of width by height cells, with the
// board's favorites marked.
//
// Parameters:
//   - t: the test.
//   - width: the canvas width.
//   - height: the canvas height.
//   - area: where the panel goes.
//   - st: the playback state to show.
//   - state: the view state, or nil for the board's.
//
// Returns:
//   - []string: the canvas rows as plain text.
func drawnQueue(t *testing.T, width, height int, area *layout.Rect, st *playback.State, state *queueState) []string {
	t.Helper()

	if state == nil {
		state = boardQueueState(st, area.Height)
	}

	pal := gofiPalette(t)
	cv := canvas.New(width, height, pal.Base)

	drawQueue(cv, area, st, state, queueBoardMarks(st), pal)

	return strings.Split(cv.Plain(), "\n")
}

// queueCut returns the cells of line from col for width cells, which holds as long as every
// character takes one cell, as the Queue frames' characters do.
//
// Parameters:
//   - line: the row of text.
//   - col: the first cell.
//   - width: how many cells to keep.
//
// Returns:
//   - string: the cells.
func queueCut(line string, col, width int) string {
	runes := []rune(line)

	return string(runes[col : col+width])
}

// TestDrawQueueMatchesBoard covers drawQueue reproducing the Queue panel of the 120x36 board,
// cut from the board's frame, character for character.
func TestDrawQueueMatchesBoard(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(queueBoardFile())
	require.NoError(t, err)

	want := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	width, height := len([]rune(want[0])), len(want)
	area := queueBoardArea()
	st := queueBoardState()

	got := drawnQueue(t, width, height, &area, &st, nil)
	require.Len(t, got, height)

	for row := area.Row; row < area.Row+area.Height; row++ {
		assert.Equal(t, queueCut(want[row], area.Col, area.Width), queueCut(got[row], area.Col, area.Width), "row %d", row)
	}
}

// TestDrawQueueCompact covers the same queue drawn in the main panel of the compact layout at
// 80x24, 80 cells wide and 17 rows high. No 80x24 Queue board exists, so the expected rows
// follow the 120-column board's rules: the title, artist and album narrow, the toolbar and the
// lengths keep their places from the right edge, and the favorites keep their marks.
func TestDrawQueueCompact(t *testing.T) {
	t.Parallel()

	// The compact boards draw the main panel on rows 2 to 18 of 24.
	area := layout.Rect{Col: 0, Row: 0, Width: 80, Height: 17}
	st := queueBoardState()
	got := drawnQueue(t, area.Width, area.Height, &area, &st, nil)

	want := []string{
		"╭─ Queue 18 tracks · 1 h 38 min ──────  ⇄ Shuffle ─ ↻ Repeat all ─ Clear  ─────╮",
		"│   #  Title                     Artist             Album               Length │",
		"│───────────────────────────────────────────────────────────────────────────── │",
		"│   1  Angel                     Massive Attack     Mezzanine             6:18 │",
		"│   2  Risingson                 Massive Attack     Mezzanine             4:58 │",
		"│   3  Teardrop                  Massive Attack     Mezzanine             5:29 │",
		"│   4  Inertia Creeps            Massive Attack     Mezzanine             5:56 │",
		"│   5  Exchange                  Massive Attack     Mezzanine             4:11 │",
		"│▶  6  Dissolved Girl            Massive Attack     Mezzanine             6:05 │",
		"│   7  Man Next Door             Massive Attack     Mezzanine             5:55 │",
		"│*  8  Black Milk                Massive Attack     Mezzanine             6:20 │",
		"│   9  Mezzanine                 Massive Attack     Mezzanine             5:54 │",
		"│  10  Group Four                Massive Attack     Mezzanine             8:13 │",
		"│  11  (Exchange)                Massive Attack     Mezzanine             4:12 │",
		"│* 12  Glory Box                 Portishead         Dummy                 5:06 │",
		"│  13  Roads                     Portishead         Dummy                 5:05 │",
		"╰────────────────────────────────────────────────────── played 5 · up next 12 ─╯",
	}

	assert.Equal(t, want, got)
}

// TestDrawQueueScrollsToCursor covers a cursor below the visible rows scrolling the list, and
// a scroll position past the end of a shrunken queue showing its last rows.
func TestDrawQueueScrollsToCursor(t *testing.T) {
	t.Parallel()

	// panel shows six entries below its header.
	area := layout.Rect{Col: 0, Row: 0, Width: 80, Height: 10}
	st := queueBoardState()

	state := newQueueState(nil, nil)
	state.resize(area.Height)
	state.place(&st, len(st.Queue)-1)

	got := drawnQueue(t, area.Width, area.Height, &area, &st, state)
	assert.Contains(t, got[3], " 13  Roads")
	assert.Contains(t, got[8], " 18  All I Need")

	// A queue cut to three entries shows all of them from the top, whatever the old offset.
	state.offset = 12
	st.Queue = st.Queue[:3]

	got = drawnQueue(t, area.Width, area.Height, &area, &st, state)
	assert.Contains(t, got[3], "  1  Angel")
	assert.Contains(t, got[5], "  3  Teardrop")
	assert.Equal(t, "│"+strings.Repeat(" ", area.Width-2)+"│", got[6])
}

// TestDrawQueueToolbar covers the toolbar naming the repeat mode, and a panel too narrow for it
// showing the title alone.
func TestDrawQueueToolbar(t *testing.T) {
	t.Parallel()

	// cases pairs a panel width and repeat mode with the top border they draw.
	cases := []struct {
		name   string
		want   string
		repeat playback.Repeat
		width  int
	}{
		{
			name:   "repeat off",
			want:   "╭─ Queue 18 tracks · 1 h 38 min ──────  ⇄ Shuffle ─ ↻ Repeat off ─ Clear  ─────╮",
			repeat: playback.RepeatOff,
			width:  80,
		},
		{
			name:   "repeat one",
			want:   "╭─ Queue 18 tracks · 1 h 38 min ──────  ⇄ Shuffle ─ ↻ Repeat one ─ Clear  ─────╮",
			repeat: playback.RepeatOne,
			width:  80,
		},
		{
			name:   "too narrow",
			want:   "╭─ Queue 18 tracks · 1 h 38 min ─────────────────────────────────╮",
			repeat: playback.RepeatAll,
			width:  66,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			area := layout.Rect{Col: 0, Row: 0, Width: tc.width, Height: 6}
			st := queueBoardState()
			st.Repeat = tc.repeat

			got := drawnQueue(t, area.Width, area.Height, &area, &st, nil)
			assert.Equal(t, tc.want, got[0])
		})
	}
}

// TestDrawQueueEmpty covers an empty queue: the title alone, the header and no rows or footer.
func TestDrawQueueEmpty(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: 0, Row: 0, Width: 80, Height: 6}
	st := playback.State{}

	got := drawnQueue(t, area.Width, area.Height, &area, &st, newQueueState(nil, nil))

	assert.True(t, strings.HasPrefix(got[0], "╭─ Queue ───"), got[0])
	assert.Contains(t, got[1], "#  Title")
	assert.Equal(t, "│"+strings.Repeat(" ", area.Width-2)+"│", got[3])
	assert.Equal(t, "╰"+strings.Repeat("─", area.Width-2)+"╯", got[5])
}

// TestQueueLayout covers the columns at the board's width, at the compact layout's width, and
// for a queue whose numbers need four digits.
func TestQueueLayout(t *testing.T) {
	t.Parallel()

	// cases pairs the inside of a panel and a queue length with the columns they give.
	cases := []struct {
		name   string
		inside layout.Rect
		want   queueColumns
		count  int
	}{
		{
			name:   "board",
			inside: layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27},
			want: queueColumns{
				marker: 25, indexEnd: 29, title: 31, titleWidth: 30, artist: 63, artistWidth: 22,
				album: 87, albumWidth: 23, lengthEnd: 118,
			},
			count: 18,
		},
		{
			name:   "compact",
			inside: layout.Rect{Col: 1, Row: 1, Width: 78, Height: 13},
			want: queueColumns{
				marker: 1, indexEnd: 5, title: 7, titleWidth: 24, artist: 33, artistWidth: 17,
				album: 52, albumWidth: 18, lengthEnd: 78,
			},
			count: 18,
		},
		{
			name:   "thousand entries",
			inside: layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27},
			want: queueColumns{
				marker: 25, indexEnd: 30, title: 32, titleWidth: 30, artist: 64, artistWidth: 22,
				album: 88, albumWidth: 22, lengthEnd: 118,
			},
			count: 1000,
		},
		{
			name:   "too narrow",
			inside: layout.Rect{Col: 1, Row: 1, Width: 10, Height: 4},
			want: queueColumns{
				marker: 1, indexEnd: 5, title: 7, titleWidth: 0, artist: 7, artistWidth: 0,
				album: 7, albumWidth: 0, lengthEnd: 10,
			},
			count: 3,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, queueLayout(&tc.inside, tc.count))
		})
	}
}
