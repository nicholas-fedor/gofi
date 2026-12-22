// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package upnext

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// The Up next panel of the 200x50 board.
const (
	// boardPanelWidth is the width of the panel, border included.
	boardPanelWidth = 40
	// boardPanelRows is the height of the panel, border included, of the rows below the header.
	boardPanelRows = 43
)

// upNextCanvas draws the Up next panel alone on a canvas as wide as it. The panel starts from the
// canvas's second row down.
//
// Parameters:
//   - t: the test.
//   - height: the canvas's height in cells.
//   - st: the playback state.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func upNextCanvas(t *testing.T, height int, st *playback.State) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(boardPanelWidth, height, pal.Base)

	DrawPanel(cv, &layout.Rect{Col: 0, Row: 1, Width: boardPanelWidth, Height: height - 1}, st,
		&Look{scroll: scrollOffset{anchor: 0, shift: 0}, Cursor: -1}, pal)

	return cv
}

// TestUpNextPanel covers the panel of the 200x50 board:
//   - the count and length of the entries after the current one, in the top border.
//   - the whole queue, with the current entry marked.
//   - blank rows below the last entry.
func TestUpNextPanel(t *testing.T) {
	t.Parallel()

	st := designtest.HistoryState()
	rows := strings.Split(upNextCanvas(t, boardPanelRows+1, &st).Plain(), "\n")

	// wants lists the rows the panel should draw at 200x50, keyed by row.
	wants := map[int]string{
		1:  "╭─ Up next 12 · 1 h 5 min ─────────────╮",
		2:  "│   Angel                         6:18 │",
		6:  "│   Exchange                      4:11 │",
		7:  "│ ▶ Dissolved Girl                6:05 │",
		8:  "│   Man Next Door                 5:55 │",
		19: "│   All I Need                    4:28 │",
		20: "│                                      │",
		43: "╰──────────────────────────────────────╯",
	}

	for row, want := range wants {
		assert.Equal(t, want, rows[row], "row %d", row)
	}
}

// longQueue returns a playing queue of entries Track 1 to Track n, three minutes each, with the one
// at position current playing.
//
// Parameters:
//   - n: how many entries the queue has.
//   - current: the index of the entry that plays.
//
// Returns:
//   - playback.State: the state.
func longQueue(n, current int) playback.State {
	st := playback.State{Volume: 1, Status: playback.StatusPlaying}
	for i := range n {
		st.Queue = append(st.Queue, queue.Entry{ID: uint64(i + 1), Item: queue.Item{
			Title: "Track " + strconv.Itoa(i+1), Duration: designtest.MinSec(3, 0),
		}})
	}

	st.Current = st.Queue[current].ID

	return st
}

// TestUpNextPanelScrolls covers a queue longer than the panel keeping five played entries above
// the current one, cutting a long title before its length, and showing the scrollbar in the last
// column.
func TestUpNextPanelScrolls(t *testing.T) {
	t.Parallel()

	st := longQueue(60, 30)
	st.Queue[30].Item.Title = "A track whose title runs past its length"

	rows := strings.Split(upNextCanvas(t, 12, &st).Plain(), "\n")

	assert.Equal(t, "│   Track 26                      3:00▐│", rows[2])
	assert.Equal(t, "│ ▶ A track whose title runs pa…  3:00▐│", rows[7])
	assert.Equal(t, "│   Track 34                      3:00▐│", rows[10])
}

// TestUpNextScroll covers the wheel scrolling the panel:
//   - 3 rows a step from where it follows the current entry.
//   - no further than the queue's first and last entries.
//   - a key that is no step leaves it.
//   - the panel draws the scrolled entries.
//   - the panel follows the current entry again once another one plays.
func TestUpNextScroll(t *testing.T) {
	t.Parallel()

	st := longQueue(60, 30)
	scroll := scrollOffset{anchor: 0, shift: 0}

	assert.Equal(t, 25, scroll.first(&st, 10), "the panel follows the current entry")

	scroll.step(&st, 10, keymap.Down)
	assert.Equal(t, scrollOffset{anchor: st.Current, shift: 3}, scroll)
	assert.Equal(t, 28, scroll.first(&st, 10))

	scroll.step(&st, 10, keymap.Up)
	scroll.step(&st, 10, keymap.Up)
	assert.Equal(t, 22, scroll.first(&st, 10))

	scroll.step(&st, 10, "pgdown")
	assert.Equal(t, 22, scroll.first(&st, 10), "a key that is no step leaves the panel")

	pal := designtest.Palette(t)
	cv := canvas.New(boardPanelWidth, 12, pal.Base)
	DrawPanel(cv, &layout.Rect{Col: 0, Row: 1, Width: boardPanelWidth, Height: 11}, &st,
		&Look{scroll: scroll, Cursor: -1}, pal)
	assert.Equal(t, "│   Track 23                      3:00▐│", strings.Split(cv.Plain(), "\n")[2])

	for range 60 {
		scroll.step(&st, 10, keymap.Down)
	}

	assert.Equal(t, 50, scroll.first(&st, 10), "the last entry stays at the bottom")

	for range 60 {
		scroll.step(&st, 10, keymap.Up)
	}

	assert.Equal(t, 0, scroll.first(&st, 10), "the first entry stays at the top")

	st.Current = st.Queue[31].ID
	assert.Equal(t, 26, scroll.first(&st, 10), "another entry playing ends the scroll")

	short := longQueue(5, 2)
	scroll = scrollOffset{anchor: 0, shift: 0}
	scroll.step(&short, 10, keymap.Down)
	assert.Equal(t, 0, scroll.first(&short, 10), "a queue that fits does not scroll")
}

// TestUpNextPanelZones covers the zones of the panel's entries. The zone of each row inside the
// border has its entry's ID and how many entries the panel shows. The rows below the last entry
// have no zone.
func TestUpNextPanelZones(t *testing.T) {
	t.Parallel()

	st := designtest.HistoryState()
	zones := upNextCanvas(t, 22, &st).Zones()

	require.Len(t, zones, len(st.Queue))

	for i := range st.Queue {
		zone, ok := zones.At(1, 2+i)
		require.True(t, ok, "entry %d", i+1)
		assert.Equal(t, PanelZone{ID: st.Queue[i].ID, Rows: 19}, zone.Tag)
		assert.Equal(t, boardPanelWidth-style.BorderCells-1, zone.Cells.Width, "the last column holds the scrollbar")
	}

	_, ok := zones.At(1, 2+len(st.Queue))
	assert.False(t, ok, "below the last entry")
}

// TestUpNextFirst covers the first entry the panel shows:
//   - the top of a queue that fits.
//   - five played entries above the current one.
//   - the end of the queue staying at the bottom.
//   - the top of a queue with nothing current.
func TestUpNextFirst(t *testing.T) {
	t.Parallel()

	// tests lists the current position, the queue length, and the rows that fit, with the first
	// entry shown.
	tests := []struct {
		playing, length, rows, want int
	}{
		{playing: 5, length: 18, rows: 41, want: 0},
		{playing: 30, length: 60, rows: 10, want: 25},
		{playing: 3, length: 60, rows: 10, want: 0},
		{playing: 58, length: 60, rows: 10, want: 50},
		{playing: -1, length: 60, rows: 10, want: 0},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d of %d in %d rows", tt.playing, tt.length, tt.rows), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, firstRow(tt.playing, tt.length, tt.rows))
		})
	}
}

// TestUpNextColors covers the panel's styles from the 200x50 board:
//   - the muted title and dim count in the unfocused border.
//   - played entries dim.
//   - the current one in the playing color, with its marker.
//   - the entries after it in the body text, with muted lengths.
func TestUpNextColors(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.HistoryState()
	rows := strings.Split(upNextCanvas(t, 22, &st).Render(), "\n")

	// tests lists a text of the panel, the row it is on, and the style it should have.
	tests := []struct {
		text  string
		style canvas.Style
		row   int
	}{
		{text: "Up next", row: 1, style: pal.Style(theme.TextMuted, theme.Surface, true)},
		{text: "12 · 1 h 5 min", row: 1, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "╭", row: 1, style: pal.Style(theme.Border, theme.Surface, false)},
		{text: "Angel", row: 2, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "6:18", row: 2, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "▶", row: 7, style: pal.Style(theme.Playing, theme.Surface, false)},
		{text: "Dissolved Girl", row: 7, style: pal.Style(theme.Playing, theme.Surface, true)},
		{text: "6:05", row: 7, style: pal.Style(theme.TextMuted, theme.Surface, false)},
		{text: "Man Next Door", row: 8, style: pal.Style(theme.Text, theme.Surface, false)},
		{text: "5:55", row: 8, style: pal.Style(theme.TextMuted, theme.Surface, false)},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s on row %d", tt.text, tt.row), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, designtest.StyleCode(t, tt.style), designtest.StyleAt(t, rows[tt.row], tt.text))
		})
	}
}

// TestUpNextReveal covers the panel scrolling as little as it takes to show an entry, such as the
// one under its cursor:
//   - an entry in view leaves the scroll as it is.
//   - an entry below the view goes on the last row.
//   - an entry above the view goes on the first row.
//   - the scroll lasts while the current entry stays.
func TestUpNextReveal(t *testing.T) {
	t.Parallel()

	st := designtest.HistoryState()
	rows := 4
	scroll := scrollOffset{anchor: 0, shift: 0}
	follow := scroll.first(&st, rows)

	scroll.reveal(&st, rows, follow+1)
	assert.Equal(t, scrollOffset{anchor: 0, shift: 0}, scroll, "an entry in view leaves the scroll")

	scroll.reveal(&st, rows, follow+rows+2)
	assert.Equal(t, follow+3, scroll.first(&st, rows), "an entry below shows on the last row")
	assert.Equal(t, st.Current, scroll.anchor)

	scroll.reveal(&st, rows, 0)
	assert.Equal(t, 0, scroll.first(&st, rows), "an entry above shows on the first row")
}
