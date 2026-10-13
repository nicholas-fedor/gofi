// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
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
			name: "plain glyph", tr: transport{center: 18, row: 0, gap: modeGap, boxed: false, modes: false},
			shuffle: 9, prev: 13, start: 17, stop: 20, next: 22, again: 27,
		},
		{
			name: "bordered box", tr: transport{center: 22, row: 0, gap: modeGap, boxed: true, modes: false},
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
			assert.Equal(t, tt.again+2, tt.tr.slotEnd(), "the slot fits repeat one in every mode")
			assert.Equal(t, tt.again+1+modeGap, tt.tr.followCol(), "what follows sits a gap after the plain glyph")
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

// TestRepeatSlotFitsEveryGlyph covers the repeat glyph's slot fitting the glyph of every mode,
// so the slot is all that decides where the text after the controls goes.
func TestRepeatSlotFitsEveryGlyph(t *testing.T) {
	t.Parallel()

	for _, mode := range []playback.Repeat{playback.RepeatOff, playback.RepeatAll, playback.RepeatOne} {
		assert.LessOrEqual(t, canvas.Width(repeatGlyph(mode)), repeatSlot, mode.String())
	}

	assert.Equal(t, repeatSlot, canvas.Width(glyphRepeatOne), "the slot is no wider than it must be")
}

// TestVolumeKeepsItsPlace covers the volume after the controls keeping its column and its text
// in every repeat mode, in the full, compact and mini players alike.
func TestVolumeKeepsItsPlace(t *testing.T) {
	t.Parallel()

	modes := []playback.Repeat{playback.RepeatOff, playback.RepeatAll, playback.RepeatOne}
	volumes := []float64{0.72, 1}

	for _, size := range [][2]int{{120, 36}, {80, 24}, {60, 12}, {44, 30}, {37, 7}, {37, 5}} {
		rows := make([]string, 0, len(modes)*len(volumes))

		for _, mode := range modes {
			for _, volume := range volumes {
				st := designState()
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

	for _, label := range []string{volumeText(volume), " " + percentText(volume)} {
		for y, row := range rows {
			if before, _, found := strings.Cut(row, label); found {
				return fmt.Sprintf("%q at row %d, column %d", label, y, canvas.Width(before))
			}
		}
	}

	return "nowhere"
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
