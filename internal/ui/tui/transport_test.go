// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestTransportColumns covers the controls mirroring around the play/pause button, with the
// plain glyph at 37 columns and the bordered box at 44, as the boards place them.
func TestTransportColumns(t *testing.T) {
	t.Parallel()

	// tests lists a transport with the columns its controls should take.
	tests := []struct {
		name                                    string
		tr                                      transport
		shuffle, prev, start, stop, next, again int
	}{
		{
			name: "plain glyph", tr: transport{center: 18, row: 0, gap: modeGap, boxed: false},
			shuffle: 9, prev: 13, start: 17, stop: 20, next: 22, again: 27,
		},
		{
			name: "bordered box", tr: transport{center: 22, row: 0, gap: modeGap, boxed: true},
			shuffle: 11, prev: 15, start: 19, stop: 26, next: 28, again: 33,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := []int{
				tt.tr.shuffleCol(), tt.tr.prevCol(), tt.tr.buttonStart(),
				tt.tr.buttonEnd(), tt.tr.nextCol(), tt.tr.repeatCol(),
			}
			assert.Equal(t, []int{tt.shuffle, tt.prev, tt.start, tt.stop, tt.next, tt.again}, got)
			assert.Equal(t, tt.again+1, tt.tr.end(playback.RepeatAll))
			assert.Equal(t, tt.again+2, tt.tr.end(playback.RepeatOne), "repeat one is two cells wide")
		})
	}
}

// TestNarrowControls covers the smallest windows dropping the times and the volume rather
// than drawing them over the controls, and the idle player showing no times.
func TestNarrowControls(t *testing.T) {
	t.Parallel()

	st := designState()

	assert.Equal(t, "      ⇄   ▏◀  ▐ ▌  ▶▕   ↻     ", renderRows(t, 30, 5, &st)[3], "30x5 has no room for the times")
	assert.Equal(t, "      ⇄   ▏◀  ▐ ▌  ▶▕   ↻     ", renderRows(t, 30, 6, &st)[3], "30x6 has no room for the volume")

	long := designState()
	long.Position, long.Duration = mmss(62, 3), mmss(75, 0)
	assert.Equal(t, "         ⇄   ▏◀  ▐ ▌  ▶▕   ↻         ", renderRows(t, 37, 5, &long)[3],
		"times with hours do not fit beside the controls")

	idle := playback.State{Volume: 1}
	assert.Equal(t, "         ⇄   ▏◀   ▶   ▶▕   ↻         ", renderRows(t, 37, 5, &idle)[3], "idle shows no times")
}

// TestRepeatStyle covers repeat lighting up while on, and an unknown mode drawing like off.
func TestRepeatStyle(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	assert.Equal(t, pal.accent, repeatStyle(playback.RepeatAll, pal))
	assert.Equal(t, pal.accent, repeatStyle(playback.RepeatOne, pal))
	assert.Equal(t, pal.dim, repeatStyle(playback.RepeatOff, pal))
	assert.Equal(t, pal.dim, repeatStyle(playback.Repeat(9), pal))
	assert.Equal(t, glyphRepeat, repeatGlyph(playback.Repeat(9)))
}

// TestVolumeText covers the volume rounding to a whole percentage after the note glyph.
func TestVolumeText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "♪ 72%", volumeText(0.72))
	assert.Equal(t, "♪ 100%", volumeText(1))
	assert.Equal(t, "0%", percentText(0.004))
}
