// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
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
				32: "│           Massive Attack                      ⇄   ▏◀  │  ▶  │  ▶▕  ↻       ♪ 72%                     Massive Attack  │",
			},
		},
		{
			name: "idle", st: &playback.State{Volume: 1},
			wants: map[int]string{
				31: "│           Nothing playing                             ╭─────╮                                                        │",
				32: "│    ♪                                          ⇄   ▏◀  │  ▶  │  ▶▕  ↻                                                 │",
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

	assert.Equal(t, styleCode(t, pal.Style(theme.TextMuted, theme.Surface, true)), styleAt(t, rows[30], "Now playing"))
	assert.Equal(t, styleCode(t, pal.Style(theme.TextMuted, theme.Surface, true)), styleAt(t, rows[30], "Next"))
	assert.Equal(t, styleCode(t, pal.Style(theme.Text, theme.Surface, true)), styleAt(t, rows[31], "Man Next Door"))
	assert.Equal(t, styleCode(t, pal.Style(theme.Success, theme.Surface, false)), styleAt(t, rows[33], "●"))
	assert.Equal(t, styleCode(t, pal.Style(theme.TextDim, theme.Surface, false)), styleAt(t, rows[33], "Local"))
	assert.Contains(t, rows[32], sgrOf(pal.Art)+strings.Repeat(" ", artWidth), "the art placeholder")

	idle := strings.Split(render(120, 36, &playback.State{Volume: 1}, &vw, pal).Render(), "\n")
	assert.Equal(t, styleCode(t, pal.Style(theme.TextMuted, theme.Surface, true)), styleAt(t, idle[31], "Nothing playing"))
}

// TestNowPlayingFormat covers the track's format after its source, dim, in windows wide enough
// for the Up next panel, as the 200x50 board shows it: the codec, bit depth and sample rate of a
// server's track without its bitrate, and nothing for a radio station or another live stream,
// whose format the live player names. The line leaves the format out in narrower windows, for a
// track whose format is unknown, and where the row has no room for it whole.
func TestNowPlayingFormat(t *testing.T) {
	t.Parallel()

	flac, plain, long := flacState(), historyState(), flacState()
	long.Queue[5].Item.Format.Codec = strings.Repeat("X", 100)

	server, station, live := serverState(), historyState(), flacState()
	server.Queue[5].Item.Format = playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44100, Bitrate: 320}
	station.Queue[5].Item.Source = sources.RadioKey
	station.Queue[5].Item.Format = playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44100, Bitrate: 128}
	live.Stream = playback.Stream{
		Name: "SomaFM", Genre: "", Description: "", Variable: false, ICY: true,
		Format: playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
	}

	// tests lists a window size and a state with how the source line should end.
	tests := []struct {
		st            *playback.State
		name, want    string
		width, height int
	}{
		{name: "200 columns", st: &flac, width: 200, height: 50, want: "  ● Local  FLAC · 16-bit · 44.1 kHz  │"},
		{name: "beside the Up next panel", st: &flac, width: layout.UpNextMinWidth, height: 40, want: "  ● Local  FLAC · 16-bit · 44.1 kHz  │"},
		{name: "without the Up next panel", st: &flac, width: layout.UpNextMinWidth - 1, height: 40, want: "  ● Local  │"},
		{name: "no format known", st: &plain, width: 200, height: 50, want: "  ● Local  │"},
		{name: "no room for the format", st: &long, width: 200, height: 50, want: "  ● Local  │"},
		{name: "a server's track", st: &server, width: 200, height: 50, want: "  ● Navidrome  MP3 · 44.1 kHz  │"},
		{name: "a radio station", st: &station, width: 200, height: 50, want: "  ● Internet radio  │"},
		{name: "a live stream", st: &live, width: 200, height: 50, want: "  ● Local  │"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			vw := designView(t, "albums-200x50-playing.txt")
			rows := strings.Split(render(tt.width, tt.height, tt.st, &vw, gofiPalette(t)).Plain(), "\n")
			line := rows[tt.height-nowPlayingRows+3]

			assert.True(t, strings.HasSuffix(line, tt.want), "%q", line)
			assert.NotContains(t, line, "kbps", "the line names no bitrate")
		})
	}

	pal := gofiPalette(t)
	vw := designView(t, "albums-200x50-playing.txt")
	rows := strings.Split(render(200, 50, &flac, &vw, pal).Render(), "\n")

	assert.Equal(t, styleCode(t, pal.Style(theme.TextDim, theme.Surface, false)), styleAt(t, rows[47], "FLAC"))
}

// TestSourceLabel covers sourceLabel naming known, empty and unknown sources, and clock
// formatting hours and clamping negative durations to zero.
func TestSourceLabel(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Local", sourceLabel("local"))
	assert.Equal(t, "Navidrome", sourceLabel("navidrome:3"))
	assert.Equal(t, "Internet radio", sourceLabel("radio"))
	assert.Equal(t, "YouTube", sourceLabel("youtube:7"))
	assert.Equal(t, "SoundCloud", sourceLabel("soundcloud:6"), "SoundCloud keeps its capital C")
	assert.Equal(t, "Unknown", sourceLabel(""))
	assert.Equal(t, "Funkwhale", sourceLabel("funkwhale"))
	assert.Equal(t, "1:02:03", format.Clock(time.Hour+2*time.Minute+3*time.Second))
	assert.Equal(t, "0:00", format.Clock(-time.Second))
}

// TestUnlistedStatus covers internet radio showing as connected, and any other source the
// sidebar does not list as not checked yet.
func TestUnlistedStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, StatusConnected, unlistedStatus(sources.RadioKey))
	assert.Equal(t, StatusUnchecked, unlistedStatus(sources.LocalKey))
	assert.Equal(t, StatusUnchecked, unlistedStatus("navidrome:9"))
}
