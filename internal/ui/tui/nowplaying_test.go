// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestNowPlaying covers the full layout's Now playing panel in the states the boards do not
// show at 120x36: the last track without Next, paused, idle with the note in the art and no
// volume or source, and the current track's source with its own status, or with the dim dot
// when the sidebar does not list it.
func TestNowPlaying(t *testing.T) {
	t.Parallel()

	last := historyState()
	last.Current = last.Queue[len(last.Queue)-1].ID

	paused := historyState()
	paused.Status = playback.StatusPaused

	plex := historyState()
	plex.Queue[5].Item.Source = "plex:2"

	unknown := historyState()
	unknown.Queue[5].Item.Source = "jellyfin:9"

	// tests lists a state with the panel rows it should draw, keyed by row.
	tests := []struct {
		st    *playback.State
		wants map[int]string
		name  string
	}{
		{
			name: "the last track has no Next", st: &last,
			wants: map[int]string{
				30: "╭─ Now playing ────────────────────────────────────────────────────────────────────────────────────────────────────────╮",
				31: "│           All I Need                                  ╭─────╮                                                        │",
				33: "│           Mezzanine · 1998                            ╰─────╯                                               ● Local  │",
			},
		},
		{
			name: "paused", st: &paused,
			wants: map[int]string{
				32: "│           Massive Attack                   ⇄      ▏◀  │  ▶  │  ▶▕      ↻      ♪ 72%                  Massive Attack  │",
			},
		},
		{
			name: "idle", st: &playback.State{Volume: 1},
			wants: map[int]string{
				31: "│           Nothing playing                             ╭─────╮                                                        │",
				32: "│    ♪                                       ⇄      ▏◀  │  ▶  │  ▶▕      ↻                                             │",
				33: "│           Pick something from your library            ╰─────╯                                                        │",
				34: "│                ───────────────────────────────────────────────────────────────────────────────────────────────       │",
			},
		},
		{
			name: "a source that needs signing in", st: &plex,
			wants: map[int]string{
				33: "│           Mezzanine · 1998                            ╰─────╯                                                ▲ Plex  │",
			},
		},
		{
			name: "a source the sidebar does not list", st: &unknown,
			wants: map[int]string{
				33: "│           Mezzanine · 1998                            ╰─────╯                                            ● Jellyfin  │",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			vw := designView(t, "albums-120x36-playing.txt")
			rows := strings.Split(render(120, 36, tt.st, &vw, gofiPalette(t)).Plain(), "\n")

			for row, want := range tt.wants {
				assert.Equal(t, want, rows[row], "row %d", row)
			}
		})
	}
}

// TestNowPlayingColors covers the panel's styles from the 120x36 board: the border and labels on
// the surface, the cover art placeholder, the next track's title in bold, and the source's status
// dot before its dim name. Idle, the title is muted and bold, as the player bar states show.
func TestNowPlayingColors(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := historyState()
	vw := designView(t, "albums-120x36-playing.txt")
	rows := strings.Split(render(120, 36, &st, &vw, pal).Render(), "\n")

	assert.Equal(t, styleCode(t, pal.style(theme.TextMuted, theme.Surface, true)), styleAt(t, rows[30], "Now playing"))
	assert.Equal(t, styleCode(t, pal.style(theme.TextMuted, theme.Surface, true)), styleAt(t, rows[30], "Next"))
	assert.Equal(t, styleCode(t, pal.style(theme.Text, theme.Surface, true)), styleAt(t, rows[31], "Man Next Door"))
	assert.Equal(t, styleCode(t, pal.style(theme.Success, theme.Surface, false)), styleAt(t, rows[33], "●"))
	assert.Equal(t, styleCode(t, pal.style(theme.TextDim, theme.Surface, false)), styleAt(t, rows[33], "Local"))
	assert.Contains(t, rows[32], sgrOf(pal.art)+strings.Repeat(" ", artWidth), "the art placeholder")

	idle := strings.Split(render(120, 36, &playback.State{Volume: 1}, &vw, pal).Render(), "\n")
	assert.Equal(t, styleCode(t, pal.style(theme.TextMuted, theme.Surface, true)), styleAt(t, idle[31], "Nothing playing"))
}
