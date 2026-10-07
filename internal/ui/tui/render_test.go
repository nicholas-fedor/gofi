// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// mmss builds a duration from minutes and seconds.
func mmss(m, s int) time.Duration {
	return time.Duration(m)*time.Minute + time.Duration(s)*time.Second
}

// designState is the sample playback state the design boards show.
func designState() playback.State {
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

	queue := make([]playback.Entry, 0, len(tracks))
	for i, t := range tracks {
		queue = append(queue, playback.Entry{ID: uint64(i + 1), Item: playback.Item{
			Source:   "navidrome",
			Title:    t.title,
			Artist:   "Massive Attack",
			Album:    "Mezzanine",
			Year:     1998,
			Duration: t.length,
		}})
	}

	return playback.State{
		Queue:    queue,
		Current:  1,
		Position: mmss(2, 7),
		Duration: mmss(6, 5),
		Volume:   0.72,
		Status:   playback.StatusPlaying,
		Repeat:   playback.RepeatAll,
	}
}

func gofiPalette(t *testing.T) *palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := newPalette(themes[0])

	return &p
}

func TestRenderMatchesDesign(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join("testdata", "design", "*.txt"))
	require.NoError(t, err)
	require.NotEmpty(t, files)

	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			t.Parallel()

			data, err := os.ReadFile(file)
			require.NoError(t, err)

			want := strings.TrimSuffix(string(data), "\n")
			lines := strings.Split(want, "\n")
			width, height := len([]rune(lines[0])), len(lines)

			st := designState()
			got := render(width, height, &st, &view{}, gofiPalette(t)).Plain()

			assert.Equal(t, want, got)
		})
	}
}

// line returns row y of a 37x7 render of st.
func line(t *testing.T, st *playback.State, y int) string {
	t.Helper()

	rows := strings.Split(render(37, 7, st, &view{}, gofiPalette(t)).Plain(), "\n")

	return rows[y]
}

func TestPlayerStates(t *testing.T) {
	t.Parallel()

	paused := designState()
	paused.Status = playback.StatusPaused
	assert.Equal(t, "  ⇄  ▏◀   ▶   ▶▕  ↻    ♪ ▁▂▃▄▅  72%  ", line(t, &paused, 5))

	modes := designState()
	modes.Repeat = playback.RepeatOne
	modes.Shuffle = true
	modes.Volume = 1
	assert.Equal(t, "  ⇄  ▏◀  ▐ ▌  ▶▕  ↻1   ♪ ▁▂▃▄▅ 100%  ", line(t, &modes, 5))

	idle := playback.State{Volume: 1}
	assert.Equal(t, "  Nothing playing                    ", line(t, &idle, 1))
	assert.Equal(t, "  Pick something from your library   ", line(t, &idle, 2))
	assert.Equal(t, "  0:00 ●────────────────────── 0:00  ", line(t, &idle, 4))
}

func TestLongTextIsTruncated(t *testing.T) {
	t.Parallel()

	st := designState()
	st.Queue[0].Item.Title = "Dissolved Girl (Extended Version Remastered)"
	assert.Equal(t, "  Dissolved Girl (Extended Version…  ", line(t, &st, 1))

	st = designState()
	st.Queue[0].Item.Title = "Teardrop"
	st.Queue[0].Item.Artist = "Massive Attack featuring Elizabeth Fraser"
	assert.Equal(t, "  Teardrop · Massive Attack featur…  ", line(t, &st, 1))
}

func TestTooSmall(t *testing.T) {
	t.Parallel()

	st := designState()

	for _, size := range [][2]int{{29, 24}, {80, 4}, {10, 2}} {
		got := render(size[0], size[1], &st, &view{}, gofiPalette(t)).Plain()
		assert.True(t, strings.HasPrefix(got, " gofi"), "%v", size)
	}

	got := render(30, 5, &st, &view{}, gofiPalette(t)).Plain()
	assert.Contains(t, got, "Dissolved Girl", "30x5 is the smallest player")
}

func TestCursorRowUsesSelectionColors(t *testing.T) {
	t.Parallel()

	st := designState()
	p := gofiPalette(t)

	out := render(37, 12, &st, &view{cursor: 1}, p).Render()
	rows := strings.Split(out, "\n")

	assert.Contains(t, rows[3], "48;2;31;74;83", "the second up next row is the cursor row")
	assert.NotContains(t, rows[2], "48;2;31;74;83")
}

func TestSourceLabel(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Local", sourceLabel("local"))
	assert.Equal(t, "Internet radio", sourceLabel("radio"))
	assert.Equal(t, "Unknown", sourceLabel(""))
	assert.Equal(t, "Funkwhale", sourceLabel("funkwhale"))
	assert.Equal(t, "1:02:03", clock(time.Hour+2*time.Minute+3*time.Second))
	assert.Equal(t, "0:00", clock(-time.Second))
}
