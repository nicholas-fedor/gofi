// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// seekBar returns the zone of the progress bar on the rig's frame, failing the test when the
// frame has none.
func seekBar(t *testing.T, r *mouseRig) canvas.Zone {
	t.Helper()

	for _, zone := range r.m.pointer.zones {
		if _, ok := zone.Tag.(player.SeekZone); ok {
			return zone
		}
	}

	require.Fail(t, "no progress bar on the frame")

	return canvas.Zone{}
}

// TestBarPosition covers the position each column of the bar stands for:
//   - the first column is the start.
//   - each column is a step of the length over the width.
//   - the last column is a step short of the end.
//   - columns past either end stand for the ends.
func TestBarPosition(t *testing.T) {
	t.Parallel()

	bar := layout.Rect{Col: 10, Row: 0, Width: 20, Height: 1}

	// tests lists each column with the position it stands for in a 100 s track.
	tests := []struct {
		col  int
		want time.Duration
	}{
		{col: 10, want: 0},
		{col: 15, want: 25 * time.Second},
		{col: 29, want: 95 * time.Second},
		{col: 3, want: 0},
		{col: 60, want: 95 * time.Second},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, barPosition(&bar, tt.col, 100*time.Second), "column %d", tt.col)
	}

	assert.Zero(t, barPosition(&layout.Rect{Col: 0, Row: 0, Width: 0, Height: 1}, 0, time.Minute), "a bar of no width")
}

// TestDragSeek covers dragging the progress bar. The press starts the drag. The bar and the elapsed
// time follow the pointer while it moves, and a move past the bar's end keeps to the bar. The
// release seeks once to the position under it. The knob the frame draws for that position sits in
// the column released on.
func TestDragSeek(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	bar := seekBar(t, r)
	length := r.m.state.Duration
	area := layout.Rect{Col: bar.Col, Row: bar.Row, Width: bar.Width, Height: bar.Height}

	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: bar.Col + 10, Y: bar.Row, Button: tea.MouseLeft, Mod: 0}))
	require.True(t, r.m.pointer.drag.on)

	drain(t, r.m, send(r.m, tea.MouseMotionMsg{X: bar.Col + 60, Y: bar.Row + 1, Button: tea.MouseLeft, Mod: 0}))

	at := barPosition(&area, bar.Col+60, length)
	assert.Equal(t, at, r.m.pointer.drag.pos)
	assert.Contains(t, r.rows()[bar.Row], format.Clock(at), "the elapsed time follows the drag")
	assert.Equal(t, style.GlyphKnob, string([]rune(r.rows()[bar.Row])[bar.Col+60]), "the knob follows the drag")

	drain(t, r.m, send(r.m, tea.MouseMotionMsg{X: bar.Col + bar.Width + 9, Y: bar.Row, Button: tea.MouseLeft, Mod: 0}))
	assert.Equal(t, barPosition(&area, bar.Col+bar.Width-1, length), r.m.pointer.drag.pos, "the drag keeps to the bar")

	end := barPosition(&area, bar.Col+40, length)
	r.ctrl.EXPECT().Seek(mock.Anything, end).Return(nil).Once()

	drain(t, r.m, send(r.m, tea.MouseReleaseMsg{X: bar.Col + 40, Y: bar.Row, Button: tea.MouseLeft, Mod: 0}))
	assert.False(t, r.m.pointer.drag.on)
	assert.Contains(t, r.rows()[bar.Row], format.Clock(r.m.state.Position), "the bar shows the state again")
}

// TestDragEndsOnPress covers a drag whose release never came: the next press ends it without a
// seek.
func TestDragEndsOnPress(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	bar := seekBar(t, r)

	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: bar.Col + 5, Y: bar.Row, Button: tea.MouseLeft, Mod: 0}))
	require.True(t, r.m.pointer.drag.on)

	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: bar.Col + 5, Y: bar.Row - 10, Button: tea.MouseRight, Mod: 0}))
	assert.False(t, r.m.pointer.drag.on)
	assert.Nil(t, send(r.m, tea.MouseReleaseMsg{X: bar.Col + 5, Y: bar.Row, Button: tea.MouseLeft, Mod: 0}))
}

// TestNoSeekWithoutLength covers the players that have no bar to seek along: nothing current, a
// track whose length is not known, and a radio station, which draws the live row.
func TestNoSeekWithoutLength(t *testing.T) {
	t.Parallel()

	station := playback.State{
		Queue: []queue.Entry{{ID: 1, Item: queue.Item{
			Source: source.RadioKey, Ref: "http://radio.example/stream", Title: "Groove Salad", Artist: "", Album: "",
			Year: 0, Duration: 0,
		}}},
		Current: 1, Status: playback.StatusPlaying, Volume: 1,
	}
	unknown := designtest.State()
	unknown.Duration = 0

	for name, st := range map[string]playback.State{"idle": {}, "no length": unknown, "station": station} {
		r := newMouseRig(t, 120, 36)
		drain(t, r.m, send(r.m, live.StateMsg(st)))

		for _, zone := range r.m.pointer.zones {
			_, seeks := zone.Tag.(player.SeekZone)
			assert.False(t, seeks, name)
		}
	}
}

// TestWheelVolume covers the wheel over the volume at both layouts that show it. A step up turns it
// up and a step down turns it down by the volume key's step, ending a mute.
func TestWheelVolume(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}, {60, 12}} {
		r := newMouseRig(t, size[0], size[1])
		col, row := r.cellOf(t, "♪ 72%", 0)

		r.m.unmuted = 0.5

		mock.InOrder(
			r.ctrl.EXPECT().SetVolume(mock.Anything, volumeNear(0.77)).Return(nil).Once(),
			r.ctrl.EXPECT().SetVolume(mock.Anything, volumeNear(0.67)).Return(nil).Once(),
		)

		r.wheel(t, col, row, tea.MouseWheelUp)
		r.wheel(t, col+4, row, tea.MouseWheelDown)
		assert.Zero(t, r.m.unmuted, "the wheel ends a mute, %dx%d", size[0], size[1])
	}
}

// TestClickVolume covers a click on the volume at each layout that shows it. It mutes, as m does,
// and a second click restores the volume from before the mute.
func TestClickVolume(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}, {60, 12}} {
		r := newMouseRig(t, size[0], size[1])
		col, row := r.cellOf(t, "♪ 72%", 0)

		mock.InOrder(
			r.ctrl.EXPECT().SetVolume(mock.Anything, volumeNear(0)).Return(nil).Once(),
			r.ctrl.EXPECT().SetVolume(mock.Anything, volumeNear(0.72)).Return(nil).Once(),
		)

		r.click(t, col, row)
		r.m.state.Volume = 0
		r.click(t, col+2, row)
		assert.Zero(t, r.m.unmuted, "the second click ends the mute, %dx%d", size[0], size[1])
	}
}
