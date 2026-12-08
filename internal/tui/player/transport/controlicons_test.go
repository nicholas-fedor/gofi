// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/icon"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// controlRow is the controls row of the transports in the control icon tests, whose canvas has five rows.
const controlRow = 2

// TestControlIconColumns covers where the shuffle, repeat and favorite icons go at each size the
// boards draw them:
//   - shuffle and repeat two cells from their skip controls, and the star two cells after repeat.
//   - two cells wide, with their glyphs in their first cells.
//   - the volume a gap after the star.
func TestControlIconColumns(t *testing.T) {
	t.Parallel()

	// tests lists a Transport with the columns the boards give its icons.
	tests := []struct {
		name                               string
		tr                                 Transport
		shuffle, repeat, star, end, follow int
	}{
		{
			name: "120x36", tr: Transport{Center: 59, Row: controlRow, Gap: WideModeGap, Edge: 0, Follows: FollowsVolume, Boxed: true},
			shuffle: 48, repeat: 69, star: 73, end: 75, follow: 81,
		},
		{
			name: "200x50", tr: Transport{Center: 99, Row: controlRow, Gap: WideModeGap, Edge: 0, Follows: FollowsVolume, Boxed: true},
			shuffle: 88, repeat: 109, star: 113, end: 115, follow: 121,
		},
		{
			name: "80x24", tr: Transport{Center: 37, Row: controlRow, Gap: ModeGap, Edge: 0, Follows: FollowsVolume, Boxed: true},
			shuffle: 26, repeat: 47, star: 51, end: 53, follow: 56,
		},
		{
			name: "mini 120x10", tr: Transport{Center: 60, Row: controlRow, Gap: ModeGap, Edge: 0, Follows: FollowsVolume, Boxed: true},
			shuffle: 49, repeat: 70, star: 74, end: 76, follow: 79,
		},
		{
			name: "mini 44x30", tr: Transport{Center: 22, Row: controlRow, Gap: ModeGap, Edge: 0, Follows: FollowsVolume, Boxed: true},
			shuffle: 11, repeat: 32, star: 36, end: 38, follow: 41,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := designtest.State()
			got := []int{tt.tr.ShuffleCol(), tt.tr.repeatStart(), tt.tr.starStart(), tt.tr.End(&st)}
			assert.Equal(t, []int{tt.shuffle, tt.repeat, tt.star, tt.end}, got)
			assert.Equal(t, tt.tr.prevCol()-skipGap, tt.shuffle+artwork.ControlIconWidth, "two cells part the icon from previous")
			assert.Equal(t, tt.tr.nextCol()+skipWidth+skipGap, tt.repeat, "two cells part next from the icon")
			assert.Equal(t, tt.follow, tt.tr.FollowCol(&st))
		})
	}
}

// TestControlIconGlyphs covers the glyphs drawn in place of the icons without graphics:
//   - each in its icon's first cell, with repeat one's 1 in the second.
//   - in the accent while the mode is on, and in text-dim while it is off.
//   - the filled star in the accent for a favorite, and its outline in text-dim otherwise.
//   - in the border color while nothing is current, as the idle play/pause box is drawn.
//
// Nothing is drawn on the rows above and below them.
func TestControlIconGlyphs(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	tr := Transport{Center: 59, Row: controlRow, Gap: WideModeGap, Edge: 0, Follows: FollowsVolume, Boxed: true}

	playing := designtest.State()
	idle := playback.State{Volume: 1}

	// tests lists a state with the two cells its mode's icon shows and their style.
	tests := []struct {
		st        *playback.State
		name      string
		cells     string
		style     canvas.Style
		shuffle   bool
		repeat    queue.Repeat
		repeatBox bool
		star      icon.Shape
		starBox   bool
	}{
		{name: "shuffle off", st: &playing, cells: style.GlyphShuffle + " ", style: pal.Dim},
		{name: "shuffle on", st: &playing, shuffle: true, cells: style.GlyphShuffle + " ", style: pal.Accent},
		{name: "repeat off", st: &playing, repeatBox: true, cells: style.GlyphRepeat + " ", style: pal.Dim},
		{
			name: "repeat all", st: &playing, repeat: queue.RepeatAll, repeatBox: true, cells: style.GlyphRepeat + " ",
			style: pal.Accent,
		},
		{
			name: "repeat one", st: &playing, repeat: queue.RepeatOne, repeatBox: true, cells: style.GlyphRepeatOne,
			style: pal.Accent,
		},
		{name: "idle shuffle off", st: &idle, cells: style.GlyphShuffle + " ", style: pal.Border},
		{name: "idle repeat off", st: &idle, repeatBox: true, cells: style.GlyphRepeat + " ", style: pal.Border},
		{
			name: "idle repeat one", st: &idle, repeat: queue.RepeatOne, repeatBox: true, cells: style.GlyphRepeatOne,
			style: pal.Accent,
		},
		{name: "no favorite", st: &playing, star: icon.StarOutline, starBox: true, cells: style.GlyphStarOutline + " ", style: pal.Dim},
		{name: "favorite", st: &playing, star: icon.Star, starBox: true, cells: style.GlyphStar + " ", style: pal.Accent},
		{name: "idle star", st: &idle, star: icon.StarOutline, starBox: true, cells: style.GlyphStarOutline + " ", style: pal.Border},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := *tt.st
			st.Shuffle, st.Repeat = tt.shuffle, tt.repeat

			star := tt.star
			if star == 0 {
				star = icon.StarOutline
			}

			cv := canvas.New(120, 5, canvas.Style{})
			Draw(cv, tr, &st, star, nil, pal)

			left := tr.ShuffleCol()

			switch {
			case tt.repeatBox:
				left = tr.repeatStart()
			case tt.starBox:
				left = tr.starStart()
			default:
			}

			rows := strings.Split(cv.Plain(), "\n")
			assert.Equal(t, tt.cells, string([]rune(rows[controlRow])[left:left+artwork.ControlIconWidth]))
			assert.Equal(t, tt.style, cv.StyleAt(left, controlRow))

			for _, row := range []int{controlRow - 1, controlRow + 1} {
				assert.Equal(t, "  ", string([]rune(rows[row])[left:left+artwork.ControlIconWidth]), "row %d", row)
			}
		})
	}
}

// TestControlZones covers the shuffle, repeat and favorite zones taking their whole icons and nothing
// more, with no zone sharing a cell with another control's.
func TestControlZones(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.State()

	for _, tr := range []Transport{
		{Center: 59, Row: controlRow, Gap: WideModeGap, Edge: 0, Follows: FollowsVolume, Boxed: true},
		{Center: 37, Row: controlRow, Gap: ModeGap, Edge: 0, Follows: FollowsVolume, Boxed: true},
	} {
		cv := canvas.New(120, 5, canvas.Style{})
		Draw(cv, tr, &st, icon.StarOutline, nil, pal)

		zones := cv.Zones()
		require.Len(t, zones, 6)

		for i := range zones {
			for j := i + 1; j < len(zones); j++ {
				assert.False(t, overlap(&zones[i], &zones[j]), "%v and %v", zones[i].Tag, zones[j].Tag)
			}
		}

		for tag, left := range map[any]int{
			ControlZone{Key: keymap.Shuffle}: tr.ShuffleCol(), ControlZone{Key: keymap.Repeat}: tr.repeatStart(),
			FavoriteZone{}: tr.starStart(),
		} {
			for _, col := range []int{left, left + 1} {
				zone, ok := zones.At(col, controlRow)
				require.True(t, ok, "%v at %d", tag, col)
				assert.Equal(t, tag, zone.Tag, "%v at %d", tag, col)
			}

			for _, cell := range [][2]int{{left - 1, controlRow}, {left + artwork.ControlIconWidth, controlRow}, {left, controlRow - 1}} {
				zone, ok := zones.At(cell[0], cell[1])
				assert.False(t, ok && zone.Tag == tag, "%v ends at its icon, not %v", tag, cell)
			}
		}
	}
}
