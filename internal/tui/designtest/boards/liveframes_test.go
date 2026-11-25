// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestLivePlayerSizes covers the live player below the compact layout and in each mini layout:
//   - the stream title and the station on the left.
//   - the LIVE badge and the listening time in the progress row's place.
//   - the description and the stream's format on the right, where the layout has a right block.
//
// The one-line minis keep only the info line, the controls and the live row. The lowest one shows
// the short badge in the length's place.
func TestLivePlayerSizes(t *testing.T) {
	t.Parallel()

	// tests lists a window size with the player's rows at the bottom of the window.
	tests := []struct {
		rows          []string
		width, height int
	}{
		{
			width: 80, height: 24, rows: []string{
				"── Now playing ─────────────────────────────────────────────────────────────────",
				"   Bonobo - Kerala                ╭─────╮                                       ",
				"   SomaFM · Groove Salad  ⇄   ▏◀  │ ▐ ▌ │  ▶▕  ↻    ♪ 72%                       ",
				"                                  ╰─────╯             Ambient beats & grooves   ",
				"    ● LIVE  1:12:04 listening                            MP3 · 128 kbps · ICY   ",
			},
		},
		{
			width: 120, height: 10, rows: []string{
				"── Now playing ─────────────────────────────────────────────────────────────────────────────────────────────────────────",
				"   Bonobo - Kerala                                       ╭─────╮                                                        ",
				"   SomaFM · Groove Salad                         ⇄   ▏◀  │ ▐ ▌ │  ▶▕  ↻    ♪ 72%                                        ",
				"                                                         ╰─────╯                              Ambient beats & grooves   ",
				"    ● LIVE  1:12:04 listening                                                                    MP3 · 128 kbps · ICY   ",
				"                                                                                                                        ",
			},
		},
		{
			width: 60, height: 12, rows: []string{
				"────────────────────────────────────────────────────────────",
				"  Bonobo - Kerala          ╭─────╮                          ",
				"  SomaFM · Groov…  ⇄   ▏◀  │ ▐ ▌ │  ▶▕   ↻   ♪ 72%          ",
				"                           ╰─────╯  Ambient beats & groov…  ",
				"   ● LIVE  1:12:04 listening          MP3 · 128 kbps · ICY  ",
				"                                                            ",
			},
		},
		{
			width: 44, height: 30, rows: []string{
				"                                            ",
				"   Bonobo - Kerala · SomaFM · Groove Salad  ",
				"                                            ",
				"                   ╭─────╮                  ",
				"           ⇄   ▏◀  │ ▐ ▌ │  ▶▕  ↻    ♪ 72%  ",
				"                   ╰─────╯                  ",
				"   ● LIVE  1:12:04 listening                ",
			},
		},
		{
			width: 37, height: 8, rows: []string{
				"─────────────────────────────────────",
				"                                     ",
				"  Bonobo - Kerala · SomaFM · Groov…  ",
				"                                     ",
				"         ⇄   ▏◀  ▐ ▌  ▶▕   ↻  ♪ 72%  ",
				"   ● LIVE  1:12:04 listening         ",
			},
		},
		{
			width: 37, height: 7, rows: []string{
				"                                     ",
				"  Bonobo - Kerala · SomaFM · Groov…  ",
				"                                     ",
				"         ⇄   ▏◀  ▐ ▌  ▶▕   ↻  ♪ 72%  ",
				"                                     ",
				"   ● LIVE  1:12:04 listening         ",
				"                                     ",
			},
		},
		{
			width: 37, height: 6, rows: []string{
				"                                     ",
				"  Bonobo - Kerala · SomaFM · Groov…  ",
				"                                     ",
				"         ⇄   ▏◀  ▐ ▌  ▶▕   ↻  ♪ 72%  ",
				"   ● LIVE  1:12:04 listening         ",
				"                                     ",
			},
		},
		{
			width: 37, height: 5, rows: []string{
				"                                     ",
				"  Bonobo - Kerala · SomaFM · Groov…  ",
				"                                     ",
				"         ⇄   ▏◀  ▐ ▌  ▶▕   ↻  LIVE   ",
				"                                     ",
			},
		},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			st := radiotest.ScreenPlayback()
			rows := liveRows(t, tt.width, tt.height, &st)

			assert.Equal(t, tt.rows, rows[len(rows)-len(tt.rows):])
		})
	}
}

// TestLivePlayerWide covers the live player of the 200x50 board's layout, which places the
// right block as the 120x36 board does at the window's right edge: the description on the
// controls row, the source below it and the format on the live row.
func TestLivePlayerWide(t *testing.T) {
	t.Parallel()

	st := radiotest.ScreenPlayback()
	rows := liveRows(t, 200, 50, &st)
	player := rows[len(rows)-nowPlayingRows:]

	// ends lists each right block line with its row in the panel.
	ends := []struct {
		text string
		row  int
	}{
		{text: "Ambient beats & grooves", row: 2},
		{text: "● Internet radio", row: 3},
		{text: "MP3 · 128 kbps · ICY", row: 4},
	}

	for _, end := range ends {
		assert.True(t, strings.HasSuffix(player[end.row], end.text+"  │"), "%q ends the row: %q", end.text, player[end.row])
	}

	assert.True(t, strings.HasPrefix(player[4], "│            ● LIVE  1:12:04 listening   "), player[4])
	assert.True(t, strings.HasPrefix(player[1], "│           Bonobo - Kerala   "), player[1])
	assert.NotContains(t, player[0], " Next ", "no entry follows the station")
}

// TestLivePlayerNext covers a station with an entry after it:
//   - the next track takes the right block as it does for a track.
//   - the description gives way to it.
//   - the stream's format stays on the live row.
//   - the next control is not dim.
func TestLivePlayerNext(t *testing.T) {
	t.Parallel()

	st := withNext(radiotest.ScreenPlayback())

	full := liveRows(t, 120, 36, &st)
	player := full[len(full)-nowPlayingRows:]

	assert.Contains(t, player[0], " Next ─╮")
	assert.True(t, strings.HasSuffix(player[1], "Man Next Door  │"), player[1])
	assert.True(t, strings.HasSuffix(player[2], "Massive Attack  │"), player[2])
	assert.True(t, strings.HasSuffix(player[3], "● Internet radio  │"), player[3])
	assert.True(t, strings.HasSuffix(player[4], "MP3 · 128 kbps · ICY  │"), player[4])
	assert.NotContains(t, strings.Join(player, "\n"), "Ambient beats", "the next track takes the description's place")

	compact := liveRows(t, 80, 24, &st)
	assert.Equal(t, []string{
		"   Bonobo - Kerala                ╭─────╮                       Man Next Door   ",
		"   SomaFM · Groove Salad  ⇄   ▏◀  │ ▐ ▌ │  ▶▕  ↻    ♪ 72%      Massive Attack   ",
		"                                  ╰─────╯                    Mezzanine · 1998   ",
		"    ● LIVE  1:12:04 listening                            MP3 · 128 kbps · ICY   ",
	}, compact[len(compact)-4:])

	mini := liveRows(t, 120, 10, &st)
	assert.True(t, strings.HasSuffix(mini[len(mini)-3], "Ambient beats & grooves   "),
		"the block mini shows no next track, so the description keeps its place")

	pal := style.On(designtest.Palette(t).Theme, theme.Surface)
	vw := designView(t, "radio-120x36.txt")
	rendered := strings.Split(render(120, 36, &st, &vw, designtest.Palette(t)).Render(), "\n")
	controls := rendered[len(rendered)-nowPlayingRows+2]

	assert.Equal(t, designtest.StyleCode(t, pal.Dim), designtest.StyleAt(t, controls, style.GlyphPrevBar+style.GlyphPrev), "a stream cannot go back")
	assert.Equal(t, designtest.StyleCode(t, pal.Text), designtest.StyleAt(t, controls, style.GlyphNext+style.GlyphNextBar), "the next entry can play")
}

// TestLivePlayerStyles covers the colors of the 120x36 board's live player: the bold title and
// the muted station, the accent badge, the muted listening time, the dim description, source
// name and format, the connected source mark, and the dim skip controls of a station with no
// entry after it.
func TestLivePlayerStyles(t *testing.T) {
	t.Parallel()

	surface := style.On(designtest.Palette(t).Theme, theme.Surface)
	st := radiotest.ScreenPlayback()
	vw := designView(t, "radio-120x36.txt")
	rows := strings.Split(render(120, 36, &st, &vw, designtest.Palette(t)).Render(), "\n")
	player := rows[len(rows)-nowPlayingRows:]

	// tests lists a piece of text, its row in the panel and the style it starts with.
	tests := []struct {
		name  string
		text  string
		style canvas.Style
		row   int
	}{
		{"title", "Bonobo - Kerala", surface.Title, 1},
		{"station", "SomaFM · Groove Salad", surface.Muted, 2},
		{"previous", style.GlyphPrevBar + style.GlyphPrev, surface.Dim, 2},
		{"next", style.GlyphNext + style.GlyphNextBar, surface.Dim, 2},
		{"description", "Ambient beats", surface.Dim, 2},
		{"source mark", style.GlyphStatus, surface.Style(theme.Success, theme.Surface, false), 3},
		{"source", "Internet radio", surface.Dim, 3},
		{"badge", "LIVE", surface.Style(theme.AccentFg, theme.Accent, true), 4},
		{"listening", "1:12:04 listening", surface.Muted, 4},
		{"format", "MP3 · 128", surface.Dim, 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, designtest.StyleCode(t, tt.style), designtest.StyleAt(t, player[tt.row], tt.text))
		})
	}
}
