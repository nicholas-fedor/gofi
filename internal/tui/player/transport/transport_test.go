// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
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
			name: "plain glyph", tr: Transport{Center: 18, Row: 0, Gap: ModeGap, Boxed: false},
			shuffle: 9, prev: 13, start: 17, stop: 20, next: 22, again: 26,
		},
		{
			name: "bordered box", tr: Transport{Center: 22, Row: 0, Gap: ModeGap, Boxed: true},
			shuffle: 11, prev: 15, start: 19, stop: 26, next: 28, again: 32,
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
			star := tt.again + artwork.ControlIconWidth + skipGap
			assert.Equal(t, star, tt.tr.starStart(), "the star sits two cells after repeat")
			assert.Equal(t, star+artwork.ControlIconWidth, tt.tr.End())
			assert.Equal(t, star+artwork.ControlIconWidth+ModeGap, tt.tr.FollowCol(), "what follows sits a gap after the star")
		})
	}
}

// TestRepeatGlyphsFitTheIcon covers the repeat icon's cells holding the glyph of every mode, which
// stands in for the icon without graphics. So the icon is all that decides where the text after
// the controls goes.
func TestRepeatGlyphsFitTheIcon(t *testing.T) {
	t.Parallel()

	for _, mode := range []queue.Repeat{queue.RepeatOff, queue.RepeatAll, queue.RepeatOne} {
		assert.LessOrEqual(t, canvas.Width(repeatGlyph(mode)), artwork.ControlIconWidth, mode.String())
	}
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

// TestDrawEndVolume covers the volume after the controls of a player centered on column 18, whose
// favorite star ends at column 32. It needs a blank cell after the star, so it drops the note first
// and then shows nothing where space runs out.
func TestDrawEndVolume(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	tr := Transport{Center: 18, Row: 0, Gap: ModeGap, Boxed: false}
	playing := designtest.State()
	playing.Volume = 1

	// tests lists where the volume ends and what shows between the icon's end and there.
	tests := []struct {
		name  string
		shown string
		end   int
	}{
		{name: "room for the note", end: 39, shown: " ♪ 100%"},
		{name: "room for the percentage", end: 38, shown: "  100%"},
		{name: "no room", end: 36, shown: "    "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(40, 1, canvas.Style{})
			DrawEndVolume(cv, tr, tt.end, &playing, pal)

			assert.Equal(t, tt.shown, string([]rune(cv.Plain())[tr.End():tt.end]))
		})
	}
}

// TestPercentText covers the volume rounding to a whole percentage.
func TestPercentText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "72%", percentText(0.72))
	assert.Equal(t, "100%", percentText(1))
	assert.Equal(t, "0%", percentText(0.004))
}
