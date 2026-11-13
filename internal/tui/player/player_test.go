// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// The zones the player tests mark the players' parts with.
type (
	// controlTag is a transport control, by the playback key it stands for.
	controlTag struct {
		// key is the playback key.
		key string
	}
	// volumeTag is the volume.
	volumeTag struct{}
	// seekTag is the progress bar.
	seekTag struct{}
	// nowViewTag is the info block.
	nowViewTag struct{}
	// queueViewTag is the next track and the Next label.
	queueViewTag struct{}
	// upNextRowTag is a row of the mini player's up next list.
	upNextRowTag struct {
		// index is the row's position in the list.
		index int
	}
	// upNextEntryTag is an entry of the Up next panel.
	upNextEntryTag struct {
		// id is the entry's ID in the queue.
		id uint64
		// rows is how many entries the panel shows.
		rows int
	}
)

// testZones returns the zones the player tests mark with, one tag type per part.
//
// Returns:
//   - *Zones: the zones.
func testZones() *Zones {
	return &Zones{
		Control:     func(key string) any { return controlTag{key: key} },
		Volume:      volumeTag{},
		Seek:        seekTag{},
		NowView:     nowViewTag{},
		QueueView:   queueViewTag{},
		UpNextRow:   func(index int) any { return upNextRowTag{index: index} },
		UpNextEntry: func(id uint64, rows int) any { return upNextEntryTag{id: id, rows: rows} },
	}
}

// gofiPalette returns the palette of the default built-in theme.
func gofiPalette(t *testing.T) *style.Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := style.New(themes[0])

	return &p
}

// mmss returns a duration of m minutes and s seconds.
func mmss(m, s int) time.Duration {
	return time.Duration(m)*time.Minute + time.Duration(s)*time.Second
}

// designState is the sample playback state the design boards show: Mezzanine queued, its first
// track current and playing.
func designState() playback.State {
	// tracks lists the Mezzanine album tracks the design boards show, in queue order.
	tracks := []struct {
		title  string
		length time.Duration
	}{
		{"Dissolved Girl", mmss(6, 5)},
		{"Man Next Door", mmss(5, 55)},
		{"Black Milk", mmss(6, 20)},
		{"Mezzanine", mmss(5, 54)},
		{"Group Four", mmss(8, 13)},
		{"(Exchange)", mmss(4, 12)},
		{"Glory Box", mmss(5, 6)},
		{"Roads", mmss(5, 5)},
		{"Sour Times", mmss(4, 11)},
		{"La femme d’argent", mmss(7, 11)},
		{"Sexy Boy", mmss(4, 58)},
		{"Kelly Watch the Stars", mmss(3, 44)},
		{"All I Need", mmss(4, 28)},
	}

	queued := make([]queue.Entry, 0, len(tracks))
	for i, t := range tracks {
		queued = append(queued, queue.Entry{ID: uint64(i + 1), Item: queue.Item{
			Source: source.LocalKey, Title: t.title, Artist: "Massive Attack", Album: "Mezzanine", Year: 1998,
			Duration: t.length,
		}})
	}

	return playback.State{
		Queue: queued, Current: 1, Position: mmss(2, 7), Duration: mmss(6, 5), Volume: 0.72,
		Status: playback.StatusPlaying,
	}
}

// historyState is the playback state of the 200x50 board's Up next panel: five played tracks
// before the design queue, whose first track is current.
func historyState() playback.State {
	// played lists the tracks before the current one, in queue order.
	played := []struct {
		title  string
		length time.Duration
	}{
		{"Angel", mmss(6, 18)},
		{"Risingson", mmss(4, 58)},
		{"Teardrop", mmss(5, 29)},
		{"Inertia Creeps", mmss(5, 56)},
		{"Exchange", mmss(4, 11)},
	}

	st := designState()
	queued := make([]queue.Entry, 0, len(played)+len(st.Queue))

	for _, track := range played {
		queued = append(queued, queue.Entry{Item: queue.Item{
			Source: source.LocalKey, Title: track.title, Artist: "Massive Attack", Album: "Mezzanine", Year: 1998,
			Duration: track.length,
		}})
	}

	queued = append(queued, st.Queue...)
	for i := range queued {
		queued[i].ID = uint64(i + 1)
	}

	st.Queue = queued
	st.Current = uint64(len(played) + 1)

	return st
}

// styleAt returns the escape sequence of the style a rendered row draws text in.
//
// Parameters:
//   - t: the test.
//   - row: a row of [canvas.Canvas.Render].
//   - text: the text to find.
//
// Returns:
//   - string: the last escape sequence before the text.
func styleAt(t *testing.T, row, text string) string {
	t.Helper()

	at := strings.Index(row, text)
	require.GreaterOrEqual(t, at, 0, "%q is on the row", text)

	start := strings.LastIndex(row[:at], "\x1b[")
	require.GreaterOrEqual(t, start, 0, "a style precedes %q", text)

	return row[start : start+strings.IndexByte(row[start:], 'm')+1]
}

// styleCode returns the escape sequence a canvas emits for a style.
//
// Parameters:
//   - t: the test.
//   - paint: the style.
//
// Returns:
//   - string: the escape sequence.
func styleCode(t *testing.T, paint canvas.Style) string {
	t.Helper()

	cv := canvas.New(1, 1, paint)
	cv.Text(0, 0, "x", paint, 1)

	out := cv.Render()

	return out[:strings.IndexByte(out, 'm')+1]
}

// TestCentered covers centering leaving the odd cell on the left and never starting before the
// span.
func TestCentered(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 1, centered(33, 31))
	assert.Equal(t, 5, centered(40, 31))
	assert.Equal(t, 0, centered(10, 20), "text wider than the span starts at its left edge")
}

// TestDrawBlock covers the block player of the compact board:
//   - the info block, with the favorite's mark after the title.
//   - the boxed controls, with the volume after them.
//   - the progress row below.
//   - the next track mirrored on the right.
//
// The controls, the volume, the bar and the next track's rows take their zones. The columns past
// the controls are left for the next track.
func TestDrawBlock(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := designState()
	cv := canvas.New(80, 5, pal.Base)
	area, tr := InsetBlock(80, 0, 37)

	assert.Equal(t, layout.Rect{Col: 3, Row: 0, Width: 74, Height: 4}, area)
	assert.Equal(t, Transport{Center: 37, Row: 1, Gap: ModeGap, Boxed: true, Icons: true}, tr)

	free := DrawBlock(cv, &area, tr, &st, style.GlyphFavorite, nil, testZones(), pal)
	assert.Equal(t, [layout.BlockRows]int{43, 59, 43}, free)

	next, ok := st.Next()
	require.True(t, ok)

	lines := caption.TrackLines(&next, pal)
	DrawNextBlock(cv, free, area.Col+area.Width, 0, lines[:], testZones())

	assert.Equal(t, []string{
		"   Dissolved Girl *               ╭─────╮                       Man Next Door   ",
		"   Massive Attack         ⇄   ▏◀  │ ▐ ▌ │  ▶▕  ↻    ♪ 72%      Massive Attack   ",
		"   Mezzanine · 1998               ╰─────╯                    Mezzanine · 1998   ",
		"   2:07 ━━━━━━━━━━━━━━━━━━━━━━●───────────────────────────────────────── 6:05   ",
	}, strings.Split(cv.Plain(), "\n")[:4])

	zones := cv.Zones()
	for _, want := range []struct {
		tag any
		col int
		row int
	}{
		{tag: controlTag{key: "s"}, col: 26, row: 1},
		{tag: controlTag{key: "space"}, col: 37, row: 0},
		{tag: volumeTag{}, col: 52, row: 1},
		{tag: seekTag{}, col: 30, row: 3},
		{tag: queueViewTag{}, col: 70, row: 0},
	} {
		zone, found := zones.At(want.col, want.row)
		require.True(t, found, "%v", want.tag)
		assert.Equal(t, want.tag, zone.Tag)
	}
}

// TestDrawBlockIdle covers the block player with nothing current: the idle title and hint, the
// controls with no volume, and the empty bar, which takes no seek zone.
func TestDrawBlockIdle(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	idle := playback.State{Volume: 1}
	cv := canvas.New(60, 5, pal.Base)
	area, tr := InsetBlock(60, 0, 30)

	DrawBlock(cv, &area, tr, &idle, "", nil, testZones(), pal)

	assert.Equal(t, []string{
		"  Nothing playing          ╭─────╮                          ",
		"  Pick something   ⇄   ▏◀  │  ▶  │  ▶▕   ↻                  ",
		"  from your library        ╰─────╯                          ",
		"       ──────────────────────────────────────────────       ",
	}, strings.Split(cv.Plain(), "\n")[:4])

	_, found := cv.Zones().At(20, 3)
	assert.False(t, found, "the empty bar does not seek")
}

// TestDrawIdleHint covers the idle hint on the album's row where it fits. Where that row is too
// short, the hint flows from the artist's row on to the album's. It is cut only where it still
// does not fit.
func TestDrawIdleHint(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	// tests lists where each row ends with the rows the hint takes.
	tests := []struct {
		// name names the case.
		name string
		// ends are the columns just right of the space for each row.
		ends [layout.BlockRows]int
		// want are the rows.
		want []string
	}{
		{
			name: "room", ends: [layout.BlockRows]int{40, 40, 40},
			want: []string{"", "", "Pick something from your library"},
		},
		{
			name: "flows", ends: [layout.BlockRows]int{20, 16, 20},
			want: []string{"", "Pick something", "from your library"},
		},
		{
			name: "cut", ends: [layout.BlockRows]int{10, 5, 10},
			want: []string{"", "Pick", "something…"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(40, layout.BlockRows, pal.Base)
			drawIdleHint(cv, 0, 0, tt.ends, pal)

			rows := strings.Split(cv.Plain(), "\n")
			for i, want := range tt.want {
				assert.Equal(t, want, strings.TrimRight(rows[i], " "), "row %d", i)
			}

			assert.Equal(t, pal.Dim, cv.StyleAt(0, layout.BlockRows-1))
		})
	}
}

// TestDrawInfoLine covers the info line cutting the artist short where the span runs out.
func TestDrawInfoLine(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := designState()
	cv := canvas.New(30, 1, pal.Base)

	DrawInfoLine(cv, 0, 0, 30, &st, pal)
	assert.Equal(t, "Dissolved Girl · Massive Atta…", cv.Plain())
	assert.Equal(t, pal.Title, cv.StyleAt(0, 0))
}

// TestMarkInfoBlock covers the info block's rows opening the Now playing view, each as far as it
// may run beside the controls.
func TestMarkInfoBlock(t *testing.T) {
	t.Parallel()

	cv := canvas.New(80, 3, canvas.Style{})
	tr := Transport{Center: 37, Row: 1, Gap: ModeGap, Boxed: true, Icons: true}

	MarkInfoBlock(cv, 3, 0, tr, testZones())

	zones := cv.Zones()
	require.Len(t, zones, layout.BlockRows)

	for i, end := range infoEnds(tr) {
		assert.Equal(t, canvas.Zone{Tag: nowViewTag{}, Col: 3, Row: i, Width: end - 3, Height: 1}, zones[i])
	}
}
