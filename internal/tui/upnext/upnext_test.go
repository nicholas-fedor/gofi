// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package upnext

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	tablemocks "github.com/nicholas-fedor/gofi/internal/tui/components/table/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext/mocks"
)

// focusHeight is a window height of the full layout, whose Up next panel shows 27 entries.
const focusHeight = 36

// runCall returns a call whose command runs the controller call at once and requires it to
// succeed.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - ask.Call: the call.
func runCall(t *testing.T) ask.Call {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			require.NoError(t, fn(t.Context()))

			return nil
		}
	}
}

// newPanel returns a panel over st, whose Up next panel's keys drive player and whose Mini player's
// queue plays through ctrl.
//
// Parameters:
//   - t: the test.
//   - st: the playback state.
//   - player: the player the Up next panel's keys drive.
//   - ctrl: what the Mini player's queue plays through.
//
// Returns:
//   - *Panel: the panel.
func newPanel(t *testing.T, st *playback.State, player table.QueuePlayer, ctrl Jumper) *Panel {
	t.Helper()

	call := runCall(t)

	return New(table.NewQueueCursor(player, call, func() *playback.State { return st }), ctrl, call)
}

// TestRows covers the Up next panel showing the main panel's rows inside its border, which are 27
// in a window 36 rows high.
func TestRows(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 27, panelRows(36))
}

// TestNew covers the state the entries up next start with. The Up next panel follows the current
// entry and shows no cursor without focus, and the Mini player's cursor is on the first entry up
// next.
func TestNew(t *testing.T) {
	t.Parallel()

	st := longQueue(60, 30)
	panel := newPanel(t, &st, nil, nil)

	assert.Equal(t, Look{scroll: scrollOffset{anchor: 0, shift: 0}, Cursor: -1}, panel.Look())
	assert.Equal(t, 0, panel.Cursor())
}

// TestFocusKey covers the Up next panel while it has focus:
//   - taking focus puts its cursor on the current entry.
//   - the list keys move the cursor, and the panel scrolls to show it.
//   - enter plays the entry under the cursor.
//   - a key the list does not take is left to the caller.
func TestFocusKey(t *testing.T) {
	t.Parallel()

	st := longQueue(60, 30)
	player := tablemocks.NewMockQueuePlayer(t)
	panel := newPanel(t, &st, player, nil)
	rows := panelRows(focusHeight)

	panel.OpenFocus(focusHeight, &st)
	assert.Equal(t, 30, panel.FocusedLook(&st).Cursor, "the cursor starts on the current entry")
	assert.Equal(t, 25, panel.scroll.first(&st, rows), "the current entry shows without a scroll")

	for range 30 {
		cmd, ok := panel.FocusKey(keymap.Down, focusHeight, &st)
		require.True(t, ok)
		assert.Nil(t, cmd)
	}

	look := panel.FocusedLook(&st)
	assert.Equal(t, 59, look.Cursor, "the cursor stops on the last entry")
	assert.Equal(t, 33, look.scroll.first(&st, rows), "the last entry shows on the last row")

	player.EXPECT().Jump(t.Context(), st.Queue[59].ID).Return(nil).Once()

	cmd, ok := panel.FocusKey(keymap.Enter, focusHeight, &st)
	require.True(t, ok)
	require.NotNil(t, cmd)
	cmd()

	cmd, ok = panel.FocusKey("z", focusHeight, &st)
	assert.False(t, ok, "a key the list does not take")
	assert.Nil(t, cmd)
	assert.Equal(t, 59, panel.FocusedLook(&st).Cursor)
	assert.Equal(t, Look{scroll: panel.scroll, Cursor: -1}, panel.Look(), "no cursor shows without focus")
}

// TestPoint covers a click putting the Up next panel's cursor on an entry, and an entry no longer
// queued leaving it where it is.
func TestPoint(t *testing.T) {
	t.Parallel()

	st := longQueue(60, 30)
	panel := newPanel(t, &st, nil, nil)

	panel.OpenFocus(focusHeight, &st)
	panel.Point(&st, st.Queue[34].ID)
	assert.Equal(t, 34, panel.FocusedLook(&st).Cursor)

	panel.Point(&st, 999)
	assert.Equal(t, 34, panel.FocusedLook(&st).Cursor, "an entry no longer queued")
}

// TestContext covers a right click on an Up next entry, which puts the panel's cursor on the entry
// and gives the entry's item and position, or nothing for an entry no longer queued.
func TestContext(t *testing.T) {
	t.Parallel()

	st := longQueue(60, 30)
	panel := newPanel(t, &st, nil, nil)

	panel.OpenFocus(focusHeight, &st)

	item, at, ok := panel.Context(&st, st.Queue[34].ID)
	require.True(t, ok)
	assert.Equal(t, 34, panel.FocusedLook(&st).Cursor)
	assert.Equal(t, st.Queue[34].Item, item)
	assert.Equal(t, 34, at)

	_, _, ok = panel.Context(&st, 999)
	assert.False(t, ok, "an entry no longer queued")
}

// TestCursorEntry covers the entry under the Up next panel's cursor, on which the menu key opens a
// menu, and none for an empty queue.
func TestCursorEntry(t *testing.T) {
	t.Parallel()

	st := longQueue(60, 30)
	panel := newPanel(t, &st, nil, nil)

	panel.OpenFocus(focusHeight, &st)
	panel.Point(&st, st.Queue[34].ID)

	id, ok := panel.CursorEntry(&st)
	require.True(t, ok)
	assert.Equal(t, st.Queue[34].ID, id)

	_, ok = panel.CursorEntry(&playback.State{})
	assert.False(t, ok, "an empty queue")
}

// TestMiniKey covers the Mini player's queue:
//   - the list keys move its cursor over the entries up next.
//   - enter plays the entry under the cursor.
//   - a click puts the cursor on its row.
//   - enter plays nothing while no entry is up next.
func TestMiniKey(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	ctrl := mocks.NewMockJumper(t)
	panel := newPanel(t, &st, nil, ctrl)

	assert.Nil(t, panel.MiniKey(keymap.Down, &st))
	assert.Equal(t, 1, panel.Cursor())

	ctrl.EXPECT().Jump(t.Context(), st.UpNext()[1].ID).Return(nil).Once()

	cmd := panel.MiniKey(keymap.Enter, &st)
	require.NotNil(t, cmd)
	cmd()

	panel.SetCursor(4)
	assert.Equal(t, 4, panel.Cursor(), "a click puts the cursor on its row")

	idle := playback.State{}
	assert.Nil(t, panel.MiniKey(keymap.Enter, &idle), "nothing is up next")
}

// TestJumpTo covers a double-click on an entry of the Up next panel playing it.
func TestJumpTo(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	ctrl := mocks.NewMockJumper(t)
	panel := newPanel(t, &st, nil, ctrl)

	ctrl.EXPECT().Jump(t.Context(), uint64(7)).Return(nil).Once()

	cmd := panel.JumpTo(7)
	require.NotNil(t, cmd)
	cmd()
}

// TestClamp covers the Mini player's cursor staying on an entry up next as the queue shrinks, and
// on the first row once none is up next.
func TestClamp(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	panel := newPanel(t, &st, nil, nil)

	panel.SetCursor(5)
	panel.Clamp(12)
	assert.Equal(t, 5, panel.Cursor(), "the cursor's entry is still up next")

	panel.Clamp(3)
	assert.Equal(t, 2, panel.Cursor(), "the cursor moves to the last entry up next")

	panel.Clamp(0)
	assert.Equal(t, 0, panel.Cursor(), "no entry is up next")
}

// TestWheel covers a step of the wheel over the Up next panel scrolling its entries 3 rows.
func TestWheel(t *testing.T) {
	t.Parallel()

	st := longQueue(60, 30)
	panel := newPanel(t, &st, nil, nil)

	panel.Wheel(10, keymap.Down, &st)
	assert.Equal(t, scrollOffset{anchor: st.Current, shift: 3}, panel.Look().scroll)
}

// TestScrollTo covers the Up next panel's scrollbar, which starts the panel at the entry it
// selects, and another list's scrollbar, which the panel leaves to the caller.
func TestScrollTo(t *testing.T) {
	t.Parallel()

	st := longQueue(60, 30)
	panel := newPanel(t, &st, nil, nil)

	assert.True(t, panel.ScrollTo(scrollbar.To{ID: panelBar{}, First: 40, Visible: 10}, &st))
	look := panel.Look()
	assert.Equal(t, 40, look.scroll.first(&st, 10))

	assert.False(t, panel.ScrollTo(scrollbar.To{ID: "another list", First: 0, Visible: 10}, &st))
	look = panel.Look()
	assert.Equal(t, 40, look.scroll.first(&st, 10))
}
