// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestLivePlayerSizes covers the live player below the compact layout and in each mini layout:
// the stream title and the station on the left, the LIVE badge and the listening time in the
// progress row's place, and the description and the stream's format on the right where the
// layout has a right block. The one-line minis keep only the info line, the controls and the
// live row, and the lowest one shows the short badge in the length's place.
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

			st := radioScreenPlayback()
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

	st := radioScreenPlayback()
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
	assert.NotContains(t, player[0], nextLabel, "no entry follows the station")
}

// TestLivePlayerNext covers a station with an entry after it: the next track takes the right
// block as it does for a track, the description gives way to it, the stream's format stays on
// the live row, and the next control is no longer dim.
func TestLivePlayerNext(t *testing.T) {
	t.Parallel()

	st := withNext(radioScreenPlayback())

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

	pal := style.On(gofiPalette(t).Theme, theme.Surface)
	vw := designView(t, "radio-120x36.txt")
	rendered := strings.Split(render(120, 36, &st, &vw, gofiPalette(t)).Render(), "\n")
	controls := rendered[len(rendered)-nowPlayingRows+2]

	assert.Equal(t, styleCode(t, pal.Dim), styleAt(t, controls, glyphPrevBar+glyphPrev), "a stream cannot go back")
	assert.Equal(t, styleCode(t, pal.Text), styleAt(t, controls, glyphNext+glyphNextBar), "the next entry can play")
}

// TestLivePlayerStyles covers the colors of the 120x36 board's live player: the bold title and
// the muted station, the accent badge, the muted listening time, the dim description, source
// name and format, the connected source mark, and the dim skip controls of a station with no
// entry after it.
func TestLivePlayerStyles(t *testing.T) {
	t.Parallel()

	surface := style.On(gofiPalette(t).Theme, theme.Surface)
	st := radioScreenPlayback()
	vw := designView(t, "radio-120x36.txt")
	rows := strings.Split(render(120, 36, &st, &vw, gofiPalette(t)).Render(), "\n")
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
		{"previous", glyphPrevBar + glyphPrev, surface.Dim, 2},
		{"next", glyphNext + glyphNextBar, surface.Dim, 2},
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

			assert.Equal(t, styleCode(t, tt.style), styleAt(t, player[tt.row], tt.text))
		})
	}
}

// TestLiveStream covers the stream details the player shows: what the stream said, the queue
// item's codec and bitrate while the stream has said neither, and nothing for a track.
func TestLiveStream(t *testing.T) {
	t.Parallel()

	st := radioScreenPlayback()

	stream, ok := liveStream(&st)
	require.True(t, ok)
	assert.Equal(t, radioScreenStream(), stream)

	quiet := radioScreenPlayback()
	quiet.Stream = playback.Stream{Description: "Ambient beats & grooves"}
	quiet.Queue[len(quiet.Queue)-1].Item.Format = playback.Format{Codec: "AAC", Bitrate: 64}

	stream, ok = liveStream(&quiet)
	require.True(t, ok)
	assert.Equal(t, playback.Format{Codec: "AAC", Bitrate: 64}, stream.Format, "the item's format stands in")
	assert.Equal(t, "Ambient beats & grooves", stream.Description)

	track := designState()

	stream, ok = liveStream(&track)
	assert.False(t, ok)
	assert.Equal(t, playback.Stream{}, stream)
}

// TestDrawLiveRow covers the live row in narrower spans: the format left out where it does not
// fit after a gap, the listening suffix dropped next, and nothing drawn in a span too narrow for
// the badge.
func TestDrawLiveRow(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := radioScreenPlayback()

	// tests lists a span width with the row it draws, without the blank cells after it.
	tests := []struct {
		want  string
		width int
	}{
		{want: " ● LIVE  1:12:04 listening  MP3 · 128 kbps · ICY", width: 48},
		{want: " ● LIVE  1:12:04 listening", width: 47},
		{want: " ● LIVE  1:12:04 listening", width: 26},
		{want: " ● LIVE  1:12:04", width: 25},
		{want: " ● LIVE  1:12:04", width: 16},
		{want: " ● LIVE", width: 15},
		{want: " ● LIVE", width: 8},
		{want: "", width: 7},
	}

	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.width), func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(tt.width, 1, pal.Base)
			drawLiveRow(cv, 0, 0, tt.width, &st, pal)

			assert.Equal(t, tt.want, strings.TrimRight(cv.Plain(), " "))
		})
	}
}

// TestDrawLiveTimes covers the lowest player's times for a station: the listening time where it
// fits left of the controls, and the badge, or the short badge, where it fits right of them.
func TestDrawLiveTimes(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := radioScreenPlayback()
	st.Position = 4*time.Minute + 12*time.Second

	// The controls span columns 21 to 39, with repeat last.
	tr := transport{center: 30, row: 0, gap: modeGap, boxed: false, icons: false}
	controls := "  4:12" + strings.Repeat(" ", 15) + "⇄   ▏◀  ▐ ▌  ▶▕   ↻"

	// tests lists where the badge must end, with what the row holds after the controls.
	tests := []struct {
		after string
		end   int
	}{
		{after: "  ● LIVE ", end: 49},
		{after: "  LIVE ", end: 47},
		{after: "", end: 46},
	}

	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.end), func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(tt.end, 1, pal.Base)
			drawTransport(cv, tr, &st, nil, pal)
			drawLiveTimes(cv, tr, layout.Margin, tt.end, &st, pal)

			want := controls + tt.after

			assert.Equal(t, want+strings.Repeat(" ", tt.end-canvas.Width(want)), cv.Plain())
		})
	}

	long := radioScreenPlayback()
	cv := canvas.New(40, 1, pal.Base)
	drawLiveTimes(cv, transport{center: 18, row: 0, gap: modeGap, boxed: false, icons: false}, layout.Margin, 40, &long, pal)
	assert.NotContains(t, cv.Plain(), "1:12:04", "a time that reaches the controls is left out")
}

// TestLiveReconnecting covers a station whose stream redials: the reconnecting mark, in the
// accent, takes the listening time's place, and only the mark shows where the text does not fit.
func TestLiveReconnecting(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := radioScreenPlayback()
	st.Reconnecting = true

	for width, want := range map[int]string{
		48: " ● LIVE  ◐ reconnecting     MP3 · 128 kbps · ICY", 23: " ● LIVE  ◐ reconnecting", 22: " ● LIVE  ◐", 8: " ● LIVE",
	} {
		cv := canvas.New(width, 1, pal.Base)
		drawLiveRow(cv, 0, 0, width, &st, pal)
		assert.Equal(t, want, strings.TrimRight(cv.Plain(), " "), "width %d", width)
	}

	cv := canvas.New(48, 1, pal.Base)
	drawLiveRow(cv, 0, 0, 48, &st, pal)

	assert.Equal(t, pal.Accent, cv.StyleAt(9, 0), "the mark is in the accent")

	low := canvas.New(49, 1, pal.Base)
	tr := transport{center: 30, row: 0, gap: modeGap, boxed: false, icons: false}
	drawLiveTimes(low, tr, layout.Margin, 49, &st, pal)
	assert.True(t, strings.HasPrefix(low.Plain(), "  ◐ reconnecting"), low.Plain())
}

// TestUnlistedStatus covers internet radio showing as connected, and any other source the
// sidebar does not list as not checked yet.
func TestUnlistedStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, StatusConnected, unlistedStatus(sources.RadioKey))
	assert.Equal(t, StatusUnchecked, unlistedStatus(sources.LocalKey))
	assert.Equal(t, StatusUnchecked, unlistedStatus("navidrome:9"))
}
