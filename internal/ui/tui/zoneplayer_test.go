// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/live"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestNowViewZone covers the art and the info block. A click opens the Now playing view in place of
// the search or the Settings view, closing them. A second click closes it. The compact layout's
// info block opens it too.
func TestNowViewZone(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	top := 36 - nowPlayingRows

	r.clickText(t, "Search artists", 0)
	r.clickText(t, "Mezzanine · 1998", top)
	assert.False(t, r.m.view.search.Showing())
	require.True(t, r.m.view.nowPlaying.Showing())

	r.clickText(t, "Massive Attack", top)
	assert.False(t, r.m.view.nowPlaying.Showing(), "a second click closes the view")

	r.clickText(t, "⚙ Settings", 0)
	r.click(t, artCol, top+1)
	assert.Nil(t, r.m.view.settings)
	assert.True(t, r.m.view.nowPlaying.Showing())

	compact := newMouseRig(t, 80, 24)
	compact.clickText(t, "Massive Attack", 24-compactPlayerRows)
	assert.True(t, compact.m.view.nowPlaying.Showing())
}

// TestQueueViewZone covers the next track at the right of the players: the Next label and the
// next track's rows open the Queue view, from the Now playing view too.
func TestQueueViewZone(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		r := newMouseRig(t, size[0], size[1])
		top := size[1] - playerRows(layout.For(size[0], size[1]))

		r.clickText(t, "Dissolved Girl", top)
		r.clickText(t, "Next", top)
		assert.False(t, r.m.view.nowPlaying.Showing())
		assert.Equal(t, tabQueue, r.m.view.tab, "%dx%d", size[0], size[1])
	}
}

// TestMiniZones covers the mini players. The controls drive the controller, and the progress bar
// seeks. The up next rows take the cursor and play on a double-click. They scroll with the wheel.
// The shortest player shows the times in place of the bar, so it has nothing to seek.
func TestMiniZones(t *testing.T) {
	t.Parallel()

	// tests lists each mini size with how many up next rows it draws and whether it draws the
	// progress bar.
	tests := []struct {
		width, height, upNext int
		bar                   bool
	}{
		{width: 60, height: 12, upNext: 4, bar: true},
		{width: 37, height: 12, upNext: 4, bar: true},
		{width: 37, height: 8, upNext: 1, bar: true},
		{width: 37, height: 6, upNext: 0, bar: true},
		{width: 37, height: 5, upNext: 0, bar: false},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			r := newMouseRig(t, tt.width, tt.height)
			r.ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
			r.ctrl.EXPECT().Next(mock.Anything).Return(nil).Once()

			r.clickText(t, style.GlyphPauseLeft, 0)
			r.clickText(t, style.GlyphNext+style.GlyphNextBar, 0)

			if tt.bar {
				r.ctrl.EXPECT().Seek(mock.Anything, mock.AnythingOfType("time.Duration")).Return(nil).Once()
				r.clickText(t, style.GlyphKnob, 0)
			} else {
				for _, zone := range r.m.pointer.zones {
					assert.NotEqual(t, seekZone{}, zone.Tag)
				}
			}

			if tt.upNext == 0 {
				return
			}

			if tt.upNext > 1 {
				col, row := r.cellOf(t, "Black Milk", 0)
				r.click(t, col, row)
				assert.Equal(t, 1, r.m.view.cursor)

				r.wheel(t, col, row, tea.MouseWheelDown)
				assert.Equal(t, 2, r.m.view.cursor)
			}

			id := r.m.state.UpNext()[0].ID
			r.ctrl.EXPECT().Jump(mock.Anything, id).Return(nil).Once()

			col, row := r.cellOf(t, "Man Next Door", 0)
			r.doubleClick(t, col, row)
			assert.Equal(t, 0, r.m.view.cursor)
		})
	}
}

// TestIdlePlayer covers the player with nothing current: the controls still take clicks, and no
// volume shows to scroll.
func TestIdlePlayer(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	drain(t, r.m, send(r.m, live.StateMsg(playback.State{})))

	r.ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
	r.clickText(t, style.GlyphPlay, 36-nowPlayingRows)

	for _, zone := range r.m.pointer.zones {
		assert.NotEqual(t, volumeZone{}, zone.Tag)
	}
}

// TestModeIconClicks covers a click on either cell of the shuffle or repeat icon doing what s
// and r do, in the full layout and the compact one.
func TestModeIconClicks(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		r := newMouseRig(t, size[0], size[1])
		from := size[1] - nowPlayingRows

		r.ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
		r.ctrl.EXPECT().SetRepeat(mock.Anything, playback.RepeatOne).Return(nil).Once()

		col, row := r.cellOf(t, style.GlyphShuffle, from)
		r.click(t, col+1, row)

		col, row = r.cellOf(t, style.GlyphRepeat, from)
		r.click(t, col, row)
	}
}
