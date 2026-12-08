// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/icon"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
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
			name: "plain glyph", tr: Transport{
				Center: 18, Row: 0, Gap: ModeGap, Edge: 0, Follows: FollowsVolume, Boxed: false,
			},
			shuffle: 9, prev: 13, start: 17, stop: 20, next: 22, again: 26,
		},
		{
			name: "bordered box", tr: Transport{
				Center: 22, Row: 0, Gap: ModeGap, Edge: 0, Follows: FollowsVolume, Boxed: true,
			},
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
			st := designtest.State()
			assert.Equal(t, star+artwork.ControlIconWidth, tt.tr.End(&st))
			assert.Equal(t, star+artwork.ControlIconWidth+ModeGap, tt.tr.FollowCol(&st), "what follows sits a gap after the star")
		})
	}
}

// TestRepeatGlyphsFitTheIcon covers the glyph of every repeat mode fitting the repeat icon's
// cells. The glyph is drawn in place of the icon without graphics. The icon's width alone then
// sets where the text after the controls goes.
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
// repeat icon ends at column 28 and favorite star at column 32. The volume needs a blank cell after
// the controls, so it drops the note first. Where even 100% would not fit after the star, the star
// gives way, and the volume follows the repeat icon. With no room after the repeat icon either,
// nothing shows.
func TestDrawEndVolume(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	playing := designtest.State()
	playing.Volume = 1

	// tests lists the row's edge, what shows from the repeat icon's end to there, and whether the
	// star shows.
	tests := []struct {
		name  string
		shown string
		edge  int
		star  bool
	}{
		{name: "the star and the note", edge: 39, shown: "  ☆  ♪ 100%", star: true},
		{name: "the star and the percentage", edge: 38, shown: "  ☆   100%", star: true},
		{name: "the star gives way", edge: 36, shown: "  ♪ 100%", star: false},
		{name: "the percentage after repeat", edge: 33, shown: " 100%", star: false},
		{name: "no room", edge: 32, shown: "    ", star: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tr := Transport{Center: 18, Row: 0, Gap: ModeGap, Edge: tt.edge, Follows: FollowsVolume, Boxed: false}
			cv := canvas.New(40, 1, canvas.Style{})
			Draw(cv, tr, &playing, icon.StarOutline, nil, pal)
			DrawEndVolume(cv, tr, &playing, pal)

			assert.Equal(t, tt.shown, string([]rune(cv.Plain())[tr.repeatStart()+artwork.ControlIconWidth:tt.edge]))
			zone, _ := cv.Zones().At(tr.starStart(), 0)
			assert.Equal(t, tt.star, zone.Tag == FavoriteZone{}, "the star's zone")
		})
	}
}

// TestStarGivesWayToTimes covers the star on the five-row player's row, which gives way to the
// time left of what plays at its widest, and to a station's short LIVE badge. The star does not
// move as the time at the end flips between the length and the time left.
func TestStarGivesWayToTimes(t *testing.T) {
	t.Parallel()

	short := designtest.State()
	short.Duration, short.Position = 6*time.Minute+5*time.Second, 0

	long := short
	long.Duration = time.Hour + 2*time.Minute

	live := radio.ScreenPlayback()

	// tests lists a state and an edge with whether the star shows.
	tests := []struct {
		name string
		st   playback.State
		edge int
		star bool
	}{
		{name: "room for the time left", st: short, edge: 38, star: true},
		{name: "no room for the time left", st: short, edge: 37, star: false},
		{name: "an hour long", st: long, edge: 40, star: false},
		{name: "room for an hour", st: long, edge: 41, star: true},
		{name: "room for the LIVE badge", st: live, edge: 39, star: true},
		{name: "no room for the LIVE badge", st: live, edge: 38, star: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tr := Transport{Center: 18, Row: 0, Gap: ModeGap, Edge: tt.edge, Follows: FollowsTimes, Boxed: false}
			assert.Equal(t, tt.star, tr.starShown(&tt.st))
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
