// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestClick covers clicks on the view's zones:
//   - a click on a row selects its entry.
//   - a click on a toolbar button does what its key does.
//   - a click on a zone that is not the view's is left to the caller.
func TestClick(t *testing.T) {
	t.Parallel()

	st := designtest.QueueState()
	state, ctrl := newTestState(t, &st)

	ctrl.EXPECT().Reshuffle(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Clear(mock.Anything).Return(nil).Once()

	state.Open()

	cmd, ok := state.Click(rowZone{Index: designtest.QueueCursor})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, designtest.QueueCursor, state.cursor.Position(&st))

	for _, key := range []string{keymap.ShuffleQueue, keymap.Clear} {
		cmd, ok = state.Click(toolZone{Key: key})
		require.True(t, ok, key)
		require.NotNil(t, cmd, key)
		assert.Nil(t, cmd(), key)
	}

	cmd, ok = state.Click(repeatZone{})
	assert.False(t, ok)
	assert.Nil(t, cmd)
}

// TestContext covers a right click on a row selecting its entry and giving the entry's title with
// the queue's entries, while a toolbar button has no menu.
func TestContext(t *testing.T) {
	t.Parallel()

	st := designtest.QueueState()
	state, _ := newTestState(t, &st)

	state.Open()

	own, cmd, ok := state.Context(rowZone{Index: 2})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, state.cursor.Position(&st))
	assert.Equal(t, st.Queue[2].Item.Title, own.Title)
	assert.Equal(t, view.QueueEntries(2, len(st.Queue)), own.Entries)

	_, _, ok = state.Context(toolZone{Key: keymap.Clear})
	assert.False(t, ok)
}

// TestPick covers clicks with ctrl or shift held on entries and the menu of an entry picked.
//
// The clicks pick the entries, and the menu is titled with their count and has Remove. A right
// click on another entry and a plain click both drop them. A zone that is no entry is left alone.
func TestPick(t *testing.T) {
	t.Parallel()

	st := designtest.QueueState()
	state, _ := newTestState(t, &st)
	state.Open()

	_, ok := state.Pick(rowZone{Index: 2}, view.PickOne)
	require.True(t, ok)

	_, ok = state.Pick(rowZone{Index: 4}, view.PickRange)
	require.True(t, ok)
	assert.Equal(t, 4, state.cursor.Position(&st))
	assert.Len(t, state.Picked(), 3)

	_, ok = state.Pick(rowZone{Index: len(st.Queue)}, view.PickOne)
	assert.False(t, ok)

	own, _, ok := state.Context(rowZone{Index: 3})
	require.True(t, ok)
	assert.Equal(t, view.ContextMenu{Title: "3 tracks", Entries: pickedEntries()}, own)

	own, _, ok = state.Context(rowZone{Index: 8})
	require.True(t, ok)
	assert.Nil(t, state.Picked())
	assert.NotEqual(t, "3 tracks", own.Title)

	_, ok = state.Pick(rowZone{Index: 1}, view.PickOne)
	require.True(t, ok)

	_, ok = state.Click(rowZone{Index: 6})
	require.True(t, ok)
	assert.Nil(t, state.Picked())
}

// TestDoubleClick covers a double-click on a row playing its entry. A double-click on a toolbar
// button opens nothing and is left to the caller.
func TestDoubleClick(t *testing.T) {
	t.Parallel()

	st := designtest.QueueState()
	state, ctrl := newTestState(t, &st)

	ctrl.EXPECT().Jump(mock.Anything, st.Queue[designtest.QueueCursor].ID).Return(nil).Once()

	state.Open()

	cmd, ok := state.DoubleClick(rowZone{Index: designtest.QueueCursor})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	// The mock fails the test on a call to Clear, which it does not expect.
	cmd, ok = state.DoubleClick(toolZone{Key: keymap.Clear})
	assert.False(t, ok)
	assert.Nil(t, cmd)
}

// TestScroll covers the wheel over a row scrolling the list 3 rows and leaving the cursor on its
// entry, and the wheel over a toolbar button left to the caller.
func TestScroll(t *testing.T) {
	t.Parallel()

	st := designtest.QueueState()
	state, _ := newTestState(t, &st)

	state.Open()

	// The test view shows six entries.
	const rows = 6

	top := state.cursor.Top(&st, rows)

	cmd, ok := state.Scroll(rowZone{Index: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, designtest.QueuePlaying, state.cursor.Position(&st))
	assert.Equal(t, top+3, state.cursor.Top(&st, rows))

	cmd, ok = state.Scroll(toolZone{Key: keymap.ShuffleQueue}, keymap.Up)
	assert.False(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, top+3, state.cursor.Top(&st, rows))
}

// TestScrollTo covers the Queue view's scrollbar showing the window a press selects with the cursor
// left on its entry, and another list's scrollbar left to the caller.
func TestScrollTo(t *testing.T) {
	t.Parallel()

	st := designtest.QueueState()
	state, _ := newTestState(t, &st)

	state.Open()

	cmd, ok := state.ScrollTo(scrollbar.To{ID: listBar{}, First: 10, Visible: 6})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 10, state.cursor.Top(&st, 6))
	assert.Equal(t, designtest.QueuePlaying, state.cursor.Position(&st))

	cmd, ok = state.ScrollTo(scrollbar.To{ID: "another list", First: 0, Visible: 6})
	assert.False(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 10, state.cursor.Top(&st, 6))
}

// TestMarkToolbar covers the toolbar's buttons taking the view's zones and the caller's repeat
// zone, but not the rules between them. A toolbar that does not show marks nothing.
func TestMarkToolbar(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.QueueState()
	area := layout.Rect{Col: 0, Row: 0, Width: 80, Height: 6}
	cv := canvas.New(area.Width, area.Height, pal.Base)

	boardState(&st, area.Height).Draw(cv, &area, boardFrame(&st), pal)

	// col is the toolbar's first column, past the title, its count, the rule, and a space.
	col := len([]rune("╭─ Queue 18 tracks · 1 h 38 min ────── "))

	// tagAt returns the tag of the zone at a column of the top border.
	tagAt := func(at int) any {
		zone, _ := cv.Zones().At(at, 0)

		return zone.Tag
	}

	assert.Equal(t, toolZone{Key: keymap.ShuffleQueue}, tagAt(col))
	assert.Nil(t, tagAt(col+len([]rune(" ⇄ Shuffle "))))
	assert.Equal(t, repeatZone{}, tagAt(col+len([]rune(" ⇄ Shuffle ─ "))))
	assert.Equal(t, toolZone{Key: keymap.Clear}, tagAt(area.Width-9))

	narrow := canvas.New(area.Width, area.Height, pal.Base)
	markToolbar(narrow, 0, -1, toolbarSegments(&st, pal), repeatZone{})
	assert.Empty(t, narrow.Zones())
}

// TestBackground covers a right click on the panel's background giving the Queue view's own menu,
// with Shuffle, Repeat with the mode r switches to, and Clear.
func TestBackground(t *testing.T) {
	t.Parallel()

	st := designtest.QueueState()
	state, _ := newTestState(t, &st)

	own, cmd, ok := state.Context(view.BackgroundZone{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, view.ContextMenu{Title: title, Entries: []menu.ContextItem{
		{Ask: nil, Label: caption.ShuffleLabel, Key: keymap.ShuffleQueue},
		{Ask: nil, Label: caption.RepeatLabel + " " + playback.NextRepeat(st.Repeat).String(), Key: keymap.Repeat},
		{Ask: nil, Label: caption.ClearLabel, Key: keymap.Clear},
	}, Places: nil}, own)
}

// TestCursorZone covers the zone the menu key opens a menu at, which is the entry under the cursor,
// or none for an empty queue.
func TestCursorZone(t *testing.T) {
	t.Parallel()

	st := designtest.QueueState()
	state, _ := newTestState(t, &st)

	state.Open()
	_, _, ok := state.Context(rowZone{Index: 2})
	require.True(t, ok)
	assert.Equal(t, rowZone{Index: 2}, state.CursorZone())

	empty := playback.State{}
	idle, _ := newTestState(t, &empty)
	assert.Nil(t, idle.CursorZone())
}
