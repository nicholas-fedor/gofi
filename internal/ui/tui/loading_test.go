// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestLoadingPlayerSizes covers the player while the current track opens, at every player size:
// the loading mark takes the elapsed time's place, with the bar after it, or alone left of the
// controls of the lowest player, where only the mark fits. A station that opens shows the mark
// in its LIVE row.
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

			track := designState()
			track.Loading = true
			assert.Contains(t, renderRows(t, tt.width, tt.height, &track), tt.track)

			station := radioScreenPlayback()
			station.Loading = true
			assert.Contains(t, liveRows(t, tt.width, tt.height, &station), tt.station)
		})
	}
}

// TestLoadingMarkStyle covers the loading mark drawing in the accent in the progress row and
// beside the controls of the lowest player, where the elapsed time draws muted, and the elapsed
// time coming back once the track has opened.
func TestLoadingMarkStyle(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := designState()
	st.Loading = true

	row := canvas.New(40, 1, pal.Base)
	drawProgress(row, 0, 0, 40, &st, pal)
	require.True(t, strings.HasPrefix(row.Plain(), "◐ loading ━"), row.Plain())
	assert.Equal(t, pal.Accent, row.StyleAt(0, 0), "the mark is in the accent")

	low := canvas.New(49, 1, pal.Base)
	drawTimes(low, transport{center: 30, row: 0, gap: modeGap, boxed: false, icons: false}, layout.Margin, 49, &st, pal)
	require.True(t, strings.HasPrefix(low.Plain(), "  ◐ loading"), low.Plain())
	assert.Equal(t, pal.Accent, low.StyleAt(layout.Margin, 0))

	st.Loading = false

	row = canvas.New(40, 1, pal.Base)
	drawProgress(row, 0, 0, 40, &st, pal)
	assert.NotContains(t, row.Plain(), loadingShort, "the elapsed time is back")
	assert.Equal(t, pal.Muted, row.StyleAt(0, 0))
}

// TestElapsedTexts covers the texts in the elapsed time's place: the times, muted, and the
// loading mark and its short form, in the accent, while the entry opens.
func TestElapsedTexts(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	texts, paint := elapsedTexts(&playback.State{}, pal, "1:12:04 listening", "1:12:04")
	assert.Equal(t, []string{"1:12:04 listening", "1:12:04"}, texts)
	assert.Equal(t, pal.Muted, paint)

	texts, paint = elapsedTexts(&playback.State{Loading: true}, pal, "0:00")
	assert.Equal(t, []string{loadingText, loadingShort}, texts)
	assert.Equal(t, pal.Accent, paint)

	assert.Equal(t, loadingText, style.FirstFit(texts, 10))
	assert.Equal(t, loadingShort, style.FirstFit(texts, 9), "the text must leave a cell")
	assert.Equal(t, loadingShort, style.FirstFit(texts, 0), "the last text when none fits")
}
