// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestTransportColumns covers the controls mirroring around the play/pause button, with the
// plain glyph at 37 columns and the bordered box at 44, as the boards place them.
func TestTransportColumns(t *testing.T) {
	t.Parallel()

	// tests lists a Transport with the columns its controls should take.
	tests := []struct {
		name                                    string
		tr                                      Transport
		shuffle, prev, start, stop, next, again int
	}{
		{
			name: "plain glyph", tr: Transport{Center: 18, Row: 0, Gap: ModeGap, Boxed: false, Icons: false},
			shuffle: 9, prev: 13, start: 17, stop: 20, next: 22, again: 27,
		},
		{
			name: "bordered box", tr: Transport{Center: 22, Row: 0, Gap: ModeGap, Boxed: true, Icons: false},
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
			assert.Equal(t, tt.again+1+ModeGap, tt.tr.followCol(), "what follows sits a gap after the plain glyph")
		})
	}
}

// TestRepeatSlotFitsEveryGlyph covers the repeat glyph's slot fitting the glyph of every mode,
// so the slot is all that decides where the text after the controls goes.
func TestRepeatSlotFitsEveryGlyph(t *testing.T) {
	t.Parallel()

	for _, mode := range []playback.Repeat{playback.RepeatOff, playback.RepeatAll, playback.RepeatOne} {
		assert.LessOrEqual(t, canvas.Width(repeatGlyph(mode)), repeatSlot, mode.String())
	}

	assert.Equal(t, repeatSlot, canvas.Width(style.GlyphRepeatOne), "the slot is no wider than it must be")
}

// TestRepeatGlyph covers an unknown repeat mode drawing as repeat off does.
func TestRepeatGlyph(t *testing.T) {
	t.Parallel()

	assert.Equal(t, style.GlyphRepeat, repeatGlyph(playback.Repeat(9)))
	assert.Equal(t, style.GlyphRepeatOne, repeatGlyph(playback.RepeatOne))
	assert.False(t, repeatOn(playback.Repeat(9)))
}

// TestVolumeText covers the volume rounding to a whole percentage after the note glyph.
func TestVolumeText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "♪ 72%", volumeText(0.72))
	assert.Equal(t, "♪ 100%", volumeText(1))
	assert.Equal(t, "0%", percentText(0.004))
}
