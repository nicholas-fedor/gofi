// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// modeRow is the controls row of the transports the mode box tests draw on a five-row canvas.
const modeRow = 2

// TestModeBoxColumns covers where the shuffle and repeat boxes go at each size the boards box
// them: two cells from their skip controls, with their glyphs in their middle columns, the volume
// a gap after the repeat box, and the info rows ending two cells before the shuffle box.
func TestModeBoxColumns(t *testing.T) {
	t.Parallel()

	// tests lists a transport with the columns the boards give its boxes.
	tests := []struct {
		name                                       string
		tr                                         transport
		shuffle, shuffleGlyph, repeat, repeatGlyph int
		end, follow, info                          int
	}{
		{
			name: "120x36", tr: transport{center: 59, row: modeRow, gap: wideModeGap, boxed: true, modes: true},
			shuffle: 45, shuffleGlyph: 47, repeat: 69, repeatGlyph: 71, end: 74, follow: 80, info: 43,
		},
		{
			name: "200x50", tr: transport{center: 99, row: modeRow, gap: wideModeGap, boxed: true, modes: true},
			shuffle: 85, shuffleGlyph: 87, repeat: 109, repeatGlyph: 111, end: 114, follow: 120, info: 83,
		},
		{
			name: "80x24", tr: transport{center: 37, row: modeRow, gap: modeGap, boxed: true, modes: true},
			shuffle: 23, shuffleGlyph: 25, repeat: 47, repeatGlyph: 49, end: 52, follow: 55, info: 21,
		},
		{
			name: "mini 120x10", tr: transport{center: 60, row: modeRow, gap: modeGap, boxed: true, modes: true},
			shuffle: 46, shuffleGlyph: 48, repeat: 70, repeatGlyph: 72, end: 75, follow: 78, info: 44,
		},
		{
			name: "mini 44x30", tr: transport{center: 22, row: modeRow, gap: modeGap, boxed: true, modes: true},
			shuffle: 8, shuffleGlyph: 10, repeat: 32, repeatGlyph: 34, end: 37, follow: 40, info: 6,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := []int{tt.tr.shuffleStart(), tt.tr.shuffleCol(), tt.tr.repeatStart(), tt.tr.repeatCol(), tt.tr.modesEnd()}
			assert.Equal(t, []int{tt.shuffle, tt.shuffleGlyph, tt.repeat, tt.repeatGlyph, tt.end}, got)
			assert.Equal(t, tt.tr.prevCol()-skipGap, tt.shuffle+modeBoxWidth, "two cells part the box from previous")
			assert.Equal(t, tt.tr.nextCol()+skipWidth+skipGap, tt.repeat, "two cells part next from the box")
			assert.Equal(t, tt.follow, tt.tr.followCol())

			for _, mode := range []playback.Repeat{playback.RepeatOff, playback.RepeatAll, playback.RepeatOne} {
				assert.Equal(t, tt.end, tt.tr.end(mode), "every repeat mode shares one box width")
			}

			assert.Equal(t, tt.end, tt.tr.slotEnd())
			assert.Equal(t, tt.end, tt.tr.boxesEnd())
			assert.Equal(t, [blockRows]int{tt.info, tt.info, tt.info}, infoEnds(tt.tr))
		})
	}

	plain := transport{center: 37, row: modeRow, gap: modeGap, boxed: true, modes: false}
	assert.Equal(t, plain.buttonEnd(), plain.boxesEnd(), "without the mode boxes the button is the widest box")
}

// TestModeBoxes covers the look of the shuffle and repeat boxes in each mode: the glyph in the
// box's middle column, repeat one's 1 in the cell after it, the frame and the glyph in the accent
// while the mode is on and in text-dim while it is off, and an off frame in the border color
// while nothing is current, as the idle play/pause box is drawn.
func TestModeBoxes(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	tr := transport{center: 59, row: modeRow, gap: wideModeGap, boxed: true, modes: true}

	playing := designState()
	idle := playback.State{Volume: 1}

	// tests lists a state with the box it draws for the mode under test, as its three rows, and
	// the styles of the box's frame and its glyph.
	tests := []struct {
		st           *playback.State
		name         string
		box          [blockRows]string
		frame, glyph canvas.Style
		shuffle      bool
		repeat       playback.Repeat
		repeatBox    bool
	}{
		{
			name: "shuffle off", st: &playing, shuffle: false,
			box: [blockRows]string{"╭───╮", "│ ⇄ │", "╰───╯"}, frame: pal.dim, glyph: pal.dim,
		},
		{
			name: "shuffle on", st: &playing, shuffle: true,
			box: [blockRows]string{"╭───╮", "│ ⇄ │", "╰───╯"}, frame: pal.accent, glyph: pal.accent,
		},
		{
			name: "repeat off", st: &playing, repeat: playback.RepeatOff, repeatBox: true,
			box: [blockRows]string{"╭───╮", "│ ↻ │", "╰───╯"}, frame: pal.dim, glyph: pal.dim,
		},
		{
			name: "repeat all", st: &playing, repeat: playback.RepeatAll, repeatBox: true,
			box: [blockRows]string{"╭───╮", "│ ↻ │", "╰───╯"}, frame: pal.accent, glyph: pal.accent,
		},
		{
			name: "repeat one", st: &playing, repeat: playback.RepeatOne, repeatBox: true,
			box: [blockRows]string{"╭───╮", "│ ↻1│", "╰───╯"}, frame: pal.accent, glyph: pal.accent,
		},
		{
			name: "idle shuffle off", st: &idle, shuffle: false,
			box: [blockRows]string{"╭───╮", "│ ⇄ │", "╰───╯"}, frame: pal.border, glyph: pal.dim,
		},
		{
			name: "idle repeat off", st: &idle, repeat: playback.RepeatOff, repeatBox: true,
			box: [blockRows]string{"╭───╮", "│ ↻ │", "╰───╯"}, frame: pal.border, glyph: pal.dim,
		},
		{
			name: "idle repeat one", st: &idle, repeat: playback.RepeatOne, repeatBox: true,
			box: [blockRows]string{"╭───╮", "│ ↻1│", "╰───╯"}, frame: pal.accent, glyph: pal.accent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := *tt.st
			st.Shuffle, st.Repeat = tt.shuffle, tt.repeat

			cv := canvas.New(120, 5, canvas.Style{})
			drawTransport(cv, tr, &st, pal)

			left, glyph := tr.shuffleStart(), tr.shuffleCol()
			if tt.repeatBox {
				left, glyph = tr.repeatStart(), tr.repeatCol()
			}

			rows := strings.Split(cv.Plain(), "\n")
			for i, want := range tt.box {
				assert.Equal(t, want, string([]rune(rows[modeRow-1+i])[left:left+modeBoxWidth]), "row %d", i)
			}

			for _, cell := range [][2]int{{left, modeRow - 1}, {left, modeRow}, {left + modeBoxWidth - 1, modeRow + 1}} {
				assert.Equal(t, tt.frame, cv.StyleAt(cell[0], cell[1]), "the frame at %v", cell)
			}

			assert.Equal(t, tt.glyph, cv.StyleAt(glyph, modeRow), "the glyph")
			assert.Equal(t, left+modeGlyphInset, glyph, "the glyph sits in the middle column")
		})
	}
}

// TestModeZones covers the shuffle and repeat zones taking their whole boxes, corners and all,
// with no cell outside them and no zone sharing a cell with another control's.
func TestModeZones(t *testing.T) {
	t.Parallel()

	for _, tr := range []transport{
		{center: 59, row: modeRow, gap: wideModeGap, boxed: true, modes: true},
		{center: 37, row: modeRow, gap: modeGap, boxed: true, modes: true},
	} {
		cv := canvas.New(120, 5, canvas.Style{})
		markTransport(cv, tr, glyphRepeatOne)

		zones := cv.Zones()
		require.Len(t, zones, 5)

		for i := range zones {
			for j := i + 1; j < len(zones); j++ {
				assert.False(t, overlap(&zones[i], &zones[j]), "%v and %v", zones[i].Tag, zones[j].Tag)
			}
		}

		for key, left := range map[string]int{shuffleKey: tr.shuffleStart(), repeatKey: tr.repeatStart()} {
			right := left + modeBoxWidth - 1

			for _, cell := range [][2]int{{left, modeRow - 1}, {right, modeRow - 1}, {left, modeRow + 1}, {right, modeRow + 1}} {
				zone, ok := zones.At(cell[0], cell[1])
				require.True(t, ok, "%s at %v", key, cell)
				assert.Equal(t, transportZone{key: key}, zone.Tag, "%s at %v", key, cell)
			}

			for _, col := range []int{left - 1, right + 1} {
				zone, ok := zones.At(col, modeRow-1)
				assert.False(t, ok && zone.Tag == transportZone{key: key}, "%s ends at its box, not column %d", key, col)
			}
		}
	}
}

// TestModeBoxClicks covers a click anywhere on the shuffle or repeat box doing what s and r do,
// in the full layout and the compact one, here on the boxes' corners, which the glyphs' own
// cells are far from.
func TestModeBoxClicks(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		r := newMouseRig(t, size[0], size[1])
		from := size[1] - nowPlayingRows

		r.ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
		r.ctrl.EXPECT().SetRepeat(mock.Anything, playback.RepeatOne).Return(nil).Once()

		col, row := r.cellOf(t, edgeVertical+" "+glyphShuffle+" "+edgeVertical, from)
		r.click(t, col, row-1)

		col, row = r.cellOf(t, edgeVertical+" "+glyphRepeat+" "+edgeVertical, from)
		r.click(t, col+modeBoxWidth-1, row+1)
	}
}

// TestInfoBlockStopsBeforeModes covers the info block's rows and their zones ending two cells
// before the shuffle box, so a click on the box's corners never opens the Now playing view.
func TestInfoBlockStopsBeforeModes(t *testing.T) {
	t.Parallel()

	tr := transport{center: 59, row: modeRow, gap: wideModeGap, boxed: true, modes: true}
	cv := canvas.New(120, 5, canvas.Style{})

	markInfoBlock(cv, nowPlayingInfoCol, modeRow-1, tr)

	zones := cv.Zones()

	for row := modeRow - 1; row <= modeRow+1; row++ {
		zone, ok := zones.At(42, row)
		require.True(t, ok, "row %d", row)
		assert.Equal(t, nowViewZone{}, zone.Tag, "row %d", row)

		_, ok = zones.At(43, row)
		assert.False(t, ok, "row %d ends at column 42", row)
	}
}
