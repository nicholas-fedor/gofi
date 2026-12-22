// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// boardArea returns the Queue panel's area on the 120x36 board, border included.
//
// Returns:
//   - layout.Rect: the area.
func boardArea() layout.Rect {
	return layout.Rect{Col: 24, Row: 1, Width: 96, Height: 29}
}

// boardFavorite reports the favorites of the Queue board, which are Black Milk, Glory Box, and
// Kelly Watch the Stars.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - bool: whether the board marks it.
func boardFavorite(item *queue.Item) bool {
	return slices.Contains(designtest.QueueFavorites, item.Title)
}

// boardMarks marks the board's favorites, which are queue entries alone.
type boardMarks struct{}

// boardFrame returns what the Queue panel draws with on the board. It has the playback state, its
// favorites, and a repeat zone of its own.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - *view.Frame: the frame.
func boardFrame(st *playback.State) *view.Frame {
	return &view.Frame{Playback: st, Marks: boardMarks{}, Control: func(string) any { return repeatZone{} }}
}

// Album marks no album.
//
// Returns:
//   - bool: always false.
func (boardMarks) Album(*catalog.Album) bool { return false }

// Artist marks no artist.
//
// Returns:
//   - bool: always false.
func (boardMarks) Artist(*catalog.Artist) bool { return false }

// Track marks no track.
//
// Returns:
//   - bool: always false.
func (boardMarks) Track(*catalog.Track) bool { return false }

// Queued marks the board's favorite entries.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - bool: whether the board marks it.
func (boardMarks) Queued(item *queue.Item) bool { return boardFavorite(item) }

// repeatZone takes the place of the caller's zone of the repeat button.
type repeatZone struct{}

// boardState returns the Queue view as the board shows it, opened on the playing entry and then
// moved down twice to Black Milk.
//
// Parameters:
//   - st: the board's playback state.
//   - height: the panel height, border included.
//
// Returns:
//   - *State: the state.
func boardState(st *playback.State, height int) *State {
	state := New(&view.Runtime{Player: nil, Call: nil, State: func() *playback.State { return st }, Gone: nil})
	state.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: height})
	state.Open()

	for range designtest.QueueCursor - designtest.QueuePlaying {
		state.Key(keymap.Down, "")
	}

	return state
}

// drawn draws the Queue panel into area on a canvas of width by height cells, with the board's
// favorites marked.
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
func drawn(t *testing.T, width, height int, area *layout.Rect, st *playback.State, state *State) []string {
	t.Helper()

	if state == nil {
		state = boardState(st, area.Height)
	}

	pal := designtest.Palette(t)
	cv := canvas.New(width, height, pal.Base)

	state.Draw(cv, area, boardFrame(st), pal)

	return strings.Split(cv.Plain(), "\n")
}

// cut returns the cells of line from col for width cells. That holds as long as every character
// takes one cell.
//
// Parameters:
//   - line: the row of text.
//   - col: the first cell.
//   - width: how many cells to keep.
//
// Returns:
//   - string: the cells.
func cut(line string, col, width int) string {
	runes := []rune(line)

	return string(runes[col : col+width])
}

// TestDrawMatchesBoard covers Draw reproducing the Queue panel of the 120x36 board, cut from the
// board's frame, character for character.
func TestDrawMatchesBoard(t *testing.T) {
	t.Parallel()

	want := designtest.Frame(t, designtest.QueueBoard)
	width, height := len([]rune(want[0])), len(want)
	area := boardArea()
	st := designtest.QueueState()

	got := drawn(t, width, height, &area, &st, nil)
	require.Len(t, got, height)

	for row := area.Row; row < area.Row+area.Height; row++ {
		assert.Equal(t, cut(want[row], area.Col, area.Width), cut(got[row], area.Col, area.Width), "row %d", row)
	}
}

// TestDrawCompact covers the same queue drawn in the main panel of the compact layout at 80x24, 80
// cells wide and 17 rows high. The design has no 80x24 Queue board, and the expected rows follow
// the 120-column board's rules:
//   - the title, artist, and album narrow.
//   - the toolbar and the lengths keep their places from the right edge.
//   - the favorites keep their marks.
func TestDrawCompact(t *testing.T) {
	t.Parallel()

	// The compact boards draw the main panel on rows 2 to 18 of 24.
	area := layout.Rect{Col: 0, Row: 0, Width: 80, Height: 17}
	st := designtest.QueueState()
	got := drawn(t, area.Width, area.Height, &area, &st, nil)

	want := []string{
		"╭─ Queue 18 tracks · 1 h 38 min ──────  ⇄ Shuffle ─ ↻ Repeat all ─ Clear  ─────╮",
		"│   #  Title                     Artist             Album               Length │",
		"│───────────────────────────────────────────────────────────────────────────── │",
		"│   1  Angel                     Massive Attack     Mezzanine             6:18▐│",
		"│   2  Risingson                 Massive Attack     Mezzanine             4:58▐│",
		"│   3  Teardrop                  Massive Attack     Mezzanine             5:29▐│",
		"│   4  Inertia Creeps            Massive Attack     Mezzanine             5:56▐│",
		"│   5  Exchange                  Massive Attack     Mezzanine             4:11▐│",
		"│▶  6  Dissolved Girl            Massive Attack     Mezzanine             6:05▐│",
		"│   7  Man Next Door             Massive Attack     Mezzanine             5:55▐│",
		"│*  8  Black Milk                Massive Attack     Mezzanine             6:20▐│",
		"│   9  Mezzanine                 Massive Attack     Mezzanine             5:54▐│",
		"│  10  Group Four                Massive Attack     Mezzanine             8:13▐│",
		"│  11  (Exchange)                Massive Attack     Mezzanine             4:12▐│",
		"│* 12  Glory Box                 Portishead         Dummy                 5:06▐│",
		"│  13  Roads                     Portishead         Dummy                 5:05▐│",
		"╰────────────────────────────────────────────────────── played 5 · up next 12 ─╯",
	}

	assert.Equal(t, want, got)
}

// TestDrawScrollsToCursor covers a cursor below the visible rows scrolling the list, and a scroll
// position past the end of a shrunken queue showing its last rows.
func TestDrawScrollsToCursor(t *testing.T) {
	t.Parallel()

	// panel shows six entries below its header.
	area := layout.Rect{Col: 0, Row: 0, Width: 80, Height: 10}
	st := designtest.QueueState()

	state := New(&view.Runtime{Player: nil, Call: nil, State: func() *playback.State { return &st }, Gone: nil})
	state.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: area.Height})

	// A click on the last entry leaves the list scrolled to the top, until the draw scrolls to the
	// entry.
	state.cursor.Point(&st, len(st.Queue)-1)

	got := drawn(t, area.Width, area.Height, &area, &st, state)
	assert.Contains(t, got[3], " 13  Roads")
	assert.Contains(t, got[8], " 18  All I Need")

	// The last key scrolls the list to the last six entries. A queue cut to three entries then
	// shows the three from the top, whatever offset the list had.
	_, handled := state.Key(keymap.ListBottom, "")
	require.True(t, handled)

	st.Queue = st.Queue[:3]

	got = drawn(t, area.Width, area.Height, &area, &st, state)
	assert.Contains(t, got[3], "  1  Angel")
	assert.Contains(t, got[5], "  3  Teardrop")
	assert.Equal(t, "│"+strings.Repeat(" ", area.Width-2)+"│", got[6])
}

// TestDrawToolbar covers the toolbar showing the repeat mode, and a panel too narrow for it showing
// the title alone.
func TestDrawToolbar(t *testing.T) {
	t.Parallel()

	// cases pairs a panel width and repeat mode with the top border they draw.
	cases := []struct {
		name   string
		want   string
		repeat queue.Repeat
		width  int
	}{
		{
			name:   "repeat off",
			want:   "╭─ Queue 18 tracks · 1 h 38 min ──────  ⇄ Shuffle ─ ↻ Repeat off ─ Clear  ─────╮",
			repeat: queue.RepeatOff,
			width:  80,
		},
		{
			name:   "repeat one",
			want:   "╭─ Queue 18 tracks · 1 h 38 min ──────  ⇄ Shuffle ─ ↻ Repeat one ─ Clear  ─────╮",
			repeat: queue.RepeatOne,
			width:  80,
		},
		{
			name:   "too narrow",
			want:   "╭─ Queue 18 tracks · 1 h 38 min ─────────────────────────────────╮",
			repeat: queue.RepeatAll,
			width:  66,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			area := layout.Rect{Col: 0, Row: 0, Width: tc.width, Height: 6}
			st := designtest.QueueState()
			st.Repeat = tc.repeat

			got := drawn(t, area.Width, area.Height, &area, &st, nil)
			assert.Equal(t, tc.want, got[0])
		})
	}
}

// TestDrawEmpty covers an empty queue, which shows the title alone, the header, and no rows or
// footer.
func TestDrawEmpty(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: 0, Row: 0, Width: 80, Height: 6}
	st := playback.State{}

	got := drawn(t, area.Width, area.Height, &area, &st, New(&view.Runtime{Player: nil, Call: nil, State: nil, Gone: nil}))

	assert.True(t, strings.HasPrefix(got[0], "╭─ Queue ───"), got[0])
	assert.Contains(t, got[1], "#  Title")
	assert.Equal(t, "│"+strings.Repeat(" ", area.Width-2)+"│", got[3])
	assert.Equal(t, "╰"+strings.Repeat("─", area.Width-2)+"╯", got[5])
}
