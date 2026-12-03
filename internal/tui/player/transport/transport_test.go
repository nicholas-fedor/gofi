// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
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
				tt.tr.ShuffleCol(), tt.tr.prevCol(), tt.tr.ButtonStart(),
				tt.tr.ButtonEnd(), tt.tr.nextCol(), tt.tr.repeatStart(),
			}
			assert.Equal(t, []int{tt.shuffle, tt.prev, tt.start, tt.stop, tt.next, tt.again}, got)
			assert.Equal(t, tt.again+1, tt.tr.End(queue.RepeatAll))
			assert.Equal(t, tt.again+2, tt.tr.End(queue.RepeatOne), "repeat one is two cells wide")
			assert.Equal(t, tt.again+2, tt.tr.slotEnd(), "the slot fits repeat one in every mode")
			assert.Equal(t, tt.again+1+ModeGap, tt.tr.FollowCol(), "what follows sits a gap after the plain glyph")
		})
	}
}

// TestRepeatSlotFitsEveryGlyph covers the repeat glyph's slot fitting the glyph of every mode,
// so the slot is all that decides where the text after the controls goes.
func TestRepeatSlotFitsEveryGlyph(t *testing.T) {
	t.Parallel()

	for _, mode := range []queue.Repeat{queue.RepeatOff, queue.RepeatAll, queue.RepeatOne} {
		assert.LessOrEqual(t, canvas.Width(repeatGlyph(mode)), repeatSlot, mode.String())
	}

	assert.Equal(t, repeatSlot, canvas.Width(style.GlyphRepeatOne), "the slot is no wider than it must be")
}

// TestRepeatGlyph covers an unknown repeat mode drawing as repeat off does.
func TestRepeatGlyph(t *testing.T) {
	t.Parallel()

	assert.Equal(t, style.GlyphRepeat, repeatGlyph(queue.Repeat(9)))
	assert.Equal(t, style.GlyphRepeatOne, repeatGlyph(queue.RepeatOne))
	assert.False(t, repeatOn(queue.Repeat(9)))
}

// TestVolumeLabel covers the volume as the players show it: the note and the percentage in
// text-muted, and while muted the muted glyph and the level the output returns to in text-dim.
func TestVolumeLabel(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

	label, paint := VolumeLabel(&playback.State{Volume: 0.72}, pal)
	assert.Equal(t, "♪ 72%", label)
	assert.Equal(t, pal.Muted, paint)

	label, paint = VolumeLabel(&playback.State{Volume: 0.72, Muted: true}, pal)
	assert.Equal(t, "× 72%", label)
	assert.Equal(t, pal.Dim, paint)
}

// TestPercentText covers the volume rounding to a whole percentage.
func TestPercentText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "72%", percentText(0.72))
	assert.Equal(t, "100%", percentText(1))
	assert.Equal(t, "0%", percentText(0.004))
}

// TestElapsedTexts covers the texts in the elapsed time's place. The times show muted. While the
// entry opens, the loading mark and its short form show in the accent.
func TestElapsedTexts(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

	texts, paint := ElapsedTexts(&playback.State{}, pal, "1:12:04 listening", "1:12:04")
	assert.Equal(t, []string{"1:12:04 listening", "1:12:04"}, texts)
	assert.Equal(t, pal.Muted, paint)

	texts, paint = ElapsedTexts(&playback.State{Loading: true}, pal, "0:00")
	assert.Equal(t, []string{loadingText, loadingShort}, texts)
	assert.Equal(t, pal.Accent, paint)

	assert.Equal(t, loadingText, style.FirstFit(texts, 10))
	assert.Equal(t, loadingShort, style.FirstFit(texts, 9), "the text must leave a cell")
	assert.Equal(t, loadingShort, style.FirstFit(texts, 0), "the last text when none fits")
}
