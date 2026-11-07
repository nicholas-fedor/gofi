// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestClick covers clicks on the view's zones:
//   - a click on a row selects its entry.
//   - a click on a toolbar button does what its key does.
//   - a click on a zone that is not the view's is left to the caller.
func TestClick(t *testing.T) {
	t.Parallel()

	state, ctrl := newTestState(t)
	st := designtest.QueueState()

	openAt(state, &st)

	cmd, ok := clickAt(state, RowZone{Index: designtest.QueueCursor}, &st)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, designtest.QueueCursor, state.Position(&st))

	for _, key := range []string{keymap.ShuffleQueue, keymap.Clear} {
		cmd, ok = clickAt(state, ToolZone{Key: key}, &st)
		require.True(t, ok, key)
		require.NotNil(t, cmd, key)
		assert.Nil(t, cmd(), key)
	}

	assert.Equal(t, 1, ctrl.reshuffles)
	assert.Equal(t, 1, ctrl.clears)

	cmd, ok = clickAt(state, repeatZone{}, &st)
	assert.False(t, ok)
	assert.Nil(t, cmd)
}

// TestDoubleClick covers a double-click on a row playing its entry. A double-click on a toolbar
// button opens nothing and is left to the caller.
func TestDoubleClick(t *testing.T) {
	t.Parallel()

	state, ctrl := newTestState(t)
	st := designtest.QueueState()

	openAt(state, &st)

	cmd, ok := doubleClickAt(state, RowZone{Index: designtest.QueueCursor}, &st)
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
	assert.Equal(t, []uint64{st.Queue[designtest.QueueCursor].ID}, ctrl.jumps)

	cmd, ok = doubleClickAt(state, ToolZone{Key: keymap.Clear}, &st)
	assert.False(t, ok)
	assert.Nil(t, cmd)
	assert.Zero(t, ctrl.clears)
}

// TestScroll covers the wheel over a row moving the cursor as the arrow keys do, and the wheel
// over a toolbar button left to the caller.
func TestScroll(t *testing.T) {
	t.Parallel()

	state, _ := newTestState(t)
	st := designtest.QueueState()

	openAt(state, &st)

	cmd, ok := scrollAt(state, RowZone{Index: 0}, keymap.Down, &st)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, designtest.QueuePlaying+1, state.Position(&st))

	cmd, ok = scrollAt(state, ToolZone{Key: keymap.ShuffleQueue}, keymap.Up, &st)
	assert.False(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, designtest.QueuePlaying+1, state.Position(&st))
}

// TestPoint covers a click keeping the entries that show where they are, rather than scrolling
// the picked entry into the middle.
func TestPoint(t *testing.T) {
	t.Parallel()

	state, _ := newTestState(t)
	st := designtest.QueueState()

	openAt(state, &st)
	offset := state.offset

	state.point(&st, offset+1)

	assert.Equal(t, offset, state.offset)
	assert.Equal(t, offset+1, state.Position(&st))
}

// TestMarkToolbar covers the toolbar's buttons taking the view's zones and the caller's repeat
// zone. The rules between them take none. A toolbar that does not show marks nothing.
func TestMarkToolbar(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.QueueState()
	area := layout.Rect{Col: 0, Row: 0, Width: 80, Height: 6}
	cv := canvas.New(area.Width, area.Height, pal.Base)

	boardState(&st, area.Height).Draw(cv, &area, boardFrame(&st), pal)

	// col is the toolbar's first column, past the title, its count, the rule and a space.
	col := len([]rune("╭─ Queue 18 tracks · 1 h 38 min ────── "))

	// tagAt returns the tag of the zone at a column of the top border.
	tagAt := func(at int) any {
		zone, _ := cv.Zones().At(at, 0)

		return zone.Tag
	}

	assert.Equal(t, ToolZone{Key: keymap.ShuffleQueue}, tagAt(col))
	assert.Nil(t, tagAt(col+len([]rune(" ⇄ Shuffle "))))
	assert.Equal(t, repeatZone{}, tagAt(col+len([]rune(" ⇄ Shuffle ─ "))))
	assert.Equal(t, ToolZone{Key: keymap.Clear}, tagAt(area.Width-9))

	narrow := canvas.New(area.Width, area.Height, pal.Base)
	markToolbar(narrow, 0, -1, toolbarSegments(&st, pal), repeatZone{})
	assert.Empty(t, narrow.Zones())
}
