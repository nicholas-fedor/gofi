// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// modeRow is the controls row of the transports the mode icon tests draw on a five-row canvas.
const modeRow = 2

// TestModeIconColumns covers where the shuffle and repeat icons go at each size the boards draw
// them:
//   - two cells from their skip controls.
//   - two cells wide, with their glyphs in their first cells.
//   - the volume a gap after the repeat icon.
//   - the info rows ending two cells before the play/pause button, or before shuffle on the
//     artist row.
func TestModeIconColumns(t *testing.T) {
	t.Parallel()

	// tests lists a Transport with the columns the boards give its icons.
	tests := []struct {
		name                         string
		tr                           Transport
		shuffle, repeat, end, follow int
		info, artist                 int
	}{
		{
			name: "120x36", tr: Transport{Center: 59, Row: modeRow, Gap: WideModeGap, Boxed: true, Icons: true},
			shuffle: 48, repeat: 69, end: 71, follow: 77, info: 54, artist: 46,
		},
		{
			name: "200x50", tr: Transport{Center: 99, Row: modeRow, Gap: WideModeGap, Boxed: true, Icons: true},
			shuffle: 88, repeat: 109, end: 111, follow: 117, info: 94, artist: 86,
		},
		{
			name: "80x24", tr: Transport{Center: 37, Row: modeRow, Gap: ModeGap, Boxed: true, Icons: true},
			shuffle: 26, repeat: 47, end: 49, follow: 52, info: 32, artist: 24,
		},
		{
			name: "mini 120x10", tr: Transport{Center: 60, Row: modeRow, Gap: ModeGap, Boxed: true, Icons: true},
			shuffle: 49, repeat: 70, end: 72, follow: 75, info: 55, artist: 47,
		},
		{
			name: "mini 44x30", tr: Transport{Center: 22, Row: modeRow, Gap: ModeGap, Boxed: true, Icons: true},
			shuffle: 11, repeat: 32, end: 34, follow: 37, info: 17, artist: 9,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := []int{tt.tr.shuffleStart(), tt.tr.shuffleCol(), tt.tr.repeatStart(), tt.tr.repeatCol(), tt.tr.iconsEnd()}
			assert.Equal(t, []int{tt.shuffle, tt.shuffle, tt.repeat, tt.repeat, tt.end}, got)
			assert.Equal(t, tt.tr.prevCol()-skipGap, tt.shuffle+artwork.ModeIconWidth, "two cells part the icon from previous")
			assert.Equal(t, tt.tr.nextCol()+skipWidth+skipGap, tt.repeat, "two cells part next from the icon")
			assert.Equal(t, tt.follow, tt.tr.followCol())

			for _, mode := range []queue.Repeat{queue.RepeatOff, queue.RepeatAll, queue.RepeatOne} {
				assert.Equal(t, tt.end, tt.tr.end(mode), "every repeat mode shares one icon width")
			}

			assert.Equal(t, tt.end, tt.tr.slotEnd())
			assert.Equal(t, [layout.BlockRows]int{tt.info, tt.artist, tt.info}, infoEnds(tt.tr))
		})
	}
}

// TestModeIconGlyphs covers the glyphs that stand in for the icons without graphics:
//   - each in its icon's first cell, with repeat one's 1 in the second.
//   - in the accent while the mode is on, and in text-dim while it is off.
//   - in the border color while nothing is current, as the idle play/pause box is drawn.
//
// Nothing is drawn on the rows above and below them.
func TestModeIconGlyphs(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	tr := Transport{Center: 59, Row: modeRow, Gap: WideModeGap, Boxed: true, Icons: true}

	playing := designState()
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := *tt.st
			st.Shuffle, st.Repeat = tt.shuffle, tt.repeat

			cv := canvas.New(120, 5, canvas.Style{})
			drawTransport(cv, tr, &st, nil, testZones(), pal)

			left := tr.shuffleStart()
			if tt.repeatBox {
				left = tr.repeatStart()
			}

			rows := strings.Split(cv.Plain(), "\n")
			assert.Equal(t, tt.cells, string([]rune(rows[modeRow])[left:left+artwork.ModeIconWidth]))
			assert.Equal(t, tt.style, cv.StyleAt(left, modeRow))

			for _, row := range []int{modeRow - 1, modeRow + 1} {
				assert.Equal(t, "  ", string([]rune(rows[row])[left:left+artwork.ModeIconWidth]), "row %d", row)
			}
		})
	}
}

// TestModeZones covers the shuffle and repeat zones taking their whole icons and nothing more,
// with no zone sharing a cell with another control's.
func TestModeZones(t *testing.T) {
	t.Parallel()

	for _, tr := range []Transport{
		{Center: 59, Row: modeRow, Gap: WideModeGap, Boxed: true, Icons: true},
		{Center: 37, Row: modeRow, Gap: ModeGap, Boxed: true, Icons: true},
	} {
		cv := canvas.New(120, 5, canvas.Style{})
		markTransport(cv, tr, style.GlyphRepeatOne, testZones())

		zones := cv.Zones()
		require.Len(t, zones, 5)

		for i := range zones {
			for j := i + 1; j < len(zones); j++ {
				assert.False(t, overlap(&zones[i], &zones[j]), "%v and %v", zones[i].Tag, zones[j].Tag)
			}
		}

		for key, left := range map[string]int{keymap.Shuffle: tr.shuffleStart(), keymap.Repeat: tr.repeatStart()} {
			for _, col := range []int{left, left + 1} {
				zone, ok := zones.At(col, modeRow)
				require.True(t, ok, "%s at %d", key, col)
				assert.Equal(t, controlTag{key: key}, zone.Tag, "%s at %d", key, col)
			}

			for _, cell := range [][2]int{{left - 1, modeRow}, {left + artwork.ModeIconWidth, modeRow}, {left, modeRow - 1}} {
				zone, ok := zones.At(cell[0], cell[1])
				assert.False(t, ok && zone.Tag == controlTag{key: key}, "%s ends at its icon, not %v", key, cell)
			}
		}
	}
}
