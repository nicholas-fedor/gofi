// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// renderRows returns the rows of a plain render of st at the given size, listing the design
// albums.
func renderRows(t *testing.T, width, height int, st *playback.State) []string {
	t.Helper()

	vw := designView(t, "compact-albums")

	return strings.Split(render(width, height, st, &vw, designtest.Palette(t)).Plain(), "\n")
}

// line returns row y of a 37x7 render of st.
func line(t *testing.T, st *playback.State, y int) string {
	t.Helper()

	return renderRows(t, 37, 7, st)[y]
}

// TestPlayerStates covers the 37x7 player for paused playback and for repeat one with shuffle and
// full volume. It also covers the player with nothing playing.
func TestPlayerStates(t *testing.T) {
	t.Parallel()

	paused := designtest.State()
	paused.Status = playback.StatusPaused

	modes := designtest.State()
	modes.Repeat = queue.RepeatOne
	modes.Shuffle = true
	modes.Volume = 1

	idle := playback.State{Volume: 1}

	// tests lists a state with the rows it should draw, keyed by row.
	tests := []struct {
		name  string
		st    *playback.State
		wants map[int]string
	}{
		{
			name:  "paused shows the play glyph on the center column",
			st:    &paused,
			wants: map[int]string{3: "         ⇄   ▏◀   ▶   ▶▕   ↻  ♪ 72%  "},
		},
		{
			name:  "a wide repeat glyph drops the note before the percentage",
			st:    &modes,
			wants: map[int]string{3: "         ⇄   ▏◀  ▐ ▌  ▶▕   ↻1  100%  "},
		},
		{
			name: "idle shows no volume or times and an empty bar",
			st:   &idle,
			wants: map[int]string{
				1: "           Nothing playing           ",
				3: "         ⇄   ▏◀   ▶   ▶▕   ↻         ",
				5: "       ───────────────────────       ",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for y, want := range tt.wants {
				assert.Equal(t, want, line(t, tt.st, y), "row %d", y)
			}
		})
	}
}

// TestLongTextIsTruncated covers the centered info line cutting a long title, or a long artist
// after the title, with an ellipsis.
func TestLongTextIsTruncated(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	st.Queue[0].Item.Title = "Dissolved Girl (Extended Version Remastered)"
	assert.Equal(t, "  Dissolved Girl (Extended Version…  ", line(t, &st, 1))

	st = designtest.State()
	st.Queue[0].Item.Title = "Teardrop"
	st.Queue[0].Item.Artist = "Massive Attack featuring Elizabeth Fraser"
	assert.Equal(t, "  Teardrop · Massive Attack featur…  ", line(t, &st, 1))
}

// TestNarrowControls covers the smallest windows dropping the times and the volume rather
// than drawing them over the controls, and the idle player showing no times.
func TestNarrowControls(t *testing.T) {
	t.Parallel()

	st := designtest.State()

	assert.Equal(t, "      ⇄   ▏◀  ▐ ▌  ▶▕   ↻     ", renderRows(t, 30, 5, &st)[3], "30x5 has no room for the times")
	assert.Equal(t, "      ⇄   ▏◀  ▐ ▌  ▶▕   ↻     ", renderRows(t, 30, 6, &st)[3], "30x6 has no room for the volume")

	long := designtest.State()
	long.Position, long.Duration = designtest.MinSec(62, 3), designtest.MinSec(75, 0)
	assert.Equal(t, "         ⇄   ▏◀  ▐ ▌  ▶▕   ↻         ", renderRows(t, 37, 5, &long)[3],
		"times with hours do not fit beside the controls")

	idle := playback.State{Volume: 1}
	assert.Equal(t, "         ⇄   ▏◀   ▶   ▶▕   ↻         ", renderRows(t, 37, 5, &idle)[3], "idle shows no times")
}

// TestVolumeKeepsItsPlace covers the volume after the controls keeping its column and its text
// in every repeat mode, in the full, compact and mini players alike.
func TestVolumeKeepsItsPlace(t *testing.T) {
	t.Parallel()

	modes := []queue.Repeat{queue.RepeatOff, queue.RepeatAll, queue.RepeatOne}
	volumes := []float64{0.72, 1}

	for _, size := range [][2]int{{120, 36}, {80, 24}, {60, 12}, {44, 30}, {37, 7}, {37, 5}} {
		rows := make([]string, 0, len(modes)*len(volumes))

		for _, mode := range modes {
			for _, volume := range volumes {
				st := designtest.State()
				st.Repeat, st.Volume = mode, volume

				rows = append(rows, volumePlace(t, renderRows(t, size[0], size[1], &st), volume))
			}
		}

		for i := range rows[2:] {
			assert.Equal(t, rows[i%2], rows[i+2], "%dx%d", size[0], size[1])
		}
	}
}

// volumePlace describes where a frame draws the volume and what it reads.
//
// Parameters:
//   - t: the test.
//   - rows: the frame's rows.
//   - volume: the volume the frame shows.
//
// Returns:
//   - string: the volume's text, row and column, or that it shows nowhere.
func volumePlace(t *testing.T, rows []string, volume float64) string {
	t.Helper()

	percent := fmt.Sprintf("%d%%", int(math.Round(volume*100)))

	for _, label := range []string{style.GlyphNote + " " + percent, " " + percent} {
		for y, row := range rows {
			if before, _, found := strings.Cut(row, label); found {
				return fmt.Sprintf("%q at row %d, column %d", label, y, canvas.Width(before))
			}
		}
	}

	return "nowhere"
}

// TestIdleHintReadsWhole covers the idle hint at the players whose album row is too short for it.
// There the hint flows from the artist's row on to the album's and reads whole. A player with room
// keeps it on the album's row alone.
func TestIdleHintReadsWhole(t *testing.T) {
	t.Parallel()

	idle := playback.State{Volume: 1}

	// tests lists each window size with the info rows of its idle player.
	tests := []struct {
		// name names the case.
		name string
		// width and height are the window size.
		width, height int
		// rows are the title, artist and album rows of the player, from the top.
		rows [layout.BlockRows]string
	}{
		{
			name: "compact", width: 80, height: 24,
			rows: [layout.BlockRows]string{"   Nothing playing   ", "   Pick something from    ⇄", "   your library                   ╰"},
		},
		{
			name: "mini", width: 60, height: 12,
			rows: [layout.BlockRows]string{"  Nothing playing   ", "  Pick something   ⇄", "  from your library   "},
		},
		{
			name: "room to spare", width: 119, height: 27,
			rows: [layout.BlockRows]string{
				"   Nothing playing   ", "                                             ⇄", "   Pick something from your library                  ╰",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rows := renderRows(t, tt.width, tt.height, &idle)
			top := slices.IndexFunc(rows, func(row string) bool { return strings.Contains(row, caption.IdleTitle) })
			require.GreaterOrEqual(t, top, 0)

			info := rows[top : top+layout.BlockRows]

			for i, want := range tt.rows {
				assert.True(t, strings.HasPrefix(info[i], want), "row %d: %q", i, info[i])
				assert.NotContains(t, info[i], "…", "row %d", i)
			}
		})
	}
}

// TestQueueAreaRightEdge covers the title bar, the up next header and the queue lengths
// ending where the player ends: two cells from the edge below 80 columns and three from it.
func TestQueueAreaRightEdge(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	got := renderRows(t, 100, 20, &st)

	assert.Equal(t, "?   ", got[0][len(got[0])-4:])
	assert.Equal(t, "12 · 65 min   ", string([]rune(got[1])[100-14:]))
	assert.Equal(t, "5:55   ", got[2][len(got[2])-7:])
	assert.Equal(t, "6:05   ", got[18][len(got[18])-7:])
}

// TestLiveEntryLength covers a radio station queued after the current track. The mini player's up
// next list, the Up next panel and the Queue view read live in place of its length, in the text-dim
// lengths are drawn in. They leave the station out of the minutes.
func TestLiveEntryLength(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	station := queue.Entry{
		Item: queue.Item{Source: source.RadioKey, Ref: "http://radio.example", Title: "Dead Air"}, ID: 99,
	}
	st.Queue = append(st.Queue[:st.Index()+1:st.Index()+1], station)
	pal := designtest.Palette(t)

	vw := designView(t, "compact-albums")
	// The cursor sits past the one entry up next, so its row shows unhighlighted.
	vw.upNext.SetCursor(1)
	cv := render(60, 12, &st, &vw, pal)
	rows := strings.Split(cv.Plain(), "\n")

	assert.Equal(t, "  UP NEXT                                         1 · live", strings.TrimRight(rows[1], " "))
	assert.Equal(t, "   1 Dead Air                                         live", strings.TrimRight(rows[2], " "))
	assert.Equal(t, pal.Dim, cv.StyleAt(strings.Index(rows[2], "live"), 2), "live is drawn as lengths are")

	wide := designView(t, "compact-albums")
	frame := render(200, 50, &st, &wide, pal).Plain()
	assert.Contains(t, frame, "Up next 1 · live")
	assert.Regexp(t, `Dead Air +live`, frame)
}

// TestLoadingPlayerSizes covers the player while the current track opens, at every player size. The
// loading mark takes the elapsed time's place, with the bar after it. The lowest player has room
// only for the mark, alone left of its controls. A station that opens shows the mark in its LIVE
// row.
func TestLoadingPlayerSizes(t *testing.T) {
	t.Parallel()

	// tests lists a window size with the row the track's player and the station's player draw.
	tests := []struct {
		track, station string
		width, height  int
	}{
		{
			width: 200, height: 50,
			track:   "│           ◐ loading " + strings.Repeat("━", 59) + "●" + strings.Repeat("─", 110) + " 6:05  │",
			station: "│            ● LIVE  ◐ loading" + strings.Repeat(" ", 147) + "MP3 · 128 kbps · ICY  │",
		},
		{
			width: 120, height: 36,
			track:   "│           ◐ loading " + strings.Repeat("━", 31) + "●" + strings.Repeat("─", 58) + " 6:05  │",
			station: "│            ● LIVE  ◐ loading" + strings.Repeat(" ", 67) + "MP3 · 128 kbps · ICY  │",
		},
		{
			width: 80, height: 24,
			track:   "   ◐ loading ━━━━━━━━━━━━━━━━━━━━━●───────────────────────────────────── 6:05   ",
			station: "    ● LIVE  ◐ loading                                    MP3 · 128 kbps · ICY   ",
		},
		{
			width: 60, height: 12,
			track:   "  ◐ loading ━━━━━━━━━━━━━━●────────────────────────── 6:05  ",
			station: "   ● LIVE  ◐ loading                  MP3 · 128 kbps · ICY  ",
		},
		{
			width: 44, height: 30,
			track:   "  ◐ loading ━━━━━━━━━●─────────────── 6:05  ",
			station: "   ● LIVE  ◐ loading  MP3 · 128 kbps · ICY  ",
		},
		{
			width: 37, height: 8,
			track:   "  ◐ loading ━━━━━━●─────────── 6:05  ",
			station: "   ● LIVE  ◐ loading                 ",
		},
		{
			width: 37, height: 6,
			track:   "  ◐ loading ━━━━━━●─────────── 6:05  ",
			station: "   ● LIVE  ◐ loading                 ",
		},
		{
			width: 37, height: 5,
			track:   "  ◐      ⇄   ▏◀  ▐ ▌  ▶▕   ↻   6:05  ",
			station: "  ◐      ⇄   ▏◀  ▐ ▌  ▶▕   ↻  LIVE   ",
		},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			track := designtest.State()
			track.Loading = true
			assert.Contains(t, renderRows(t, tt.width, tt.height, &track), tt.track)

			station := radiotest.ScreenPlayback()
			station.Loading = true
			assert.Contains(t, liveRows(t, tt.width, tt.height, &station), tt.station)
		})
	}
}
