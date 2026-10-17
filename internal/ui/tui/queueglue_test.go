// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
)

// boardQueueState returns the Queue view state the Queue board shows: opened on the playing
// entry, then moved down twice to Black Milk.
//
// Parameters:
//   - t: the test.
//   - st: the board's playback state.
//   - height: the panel height, border included.
//
// Returns:
//   - *queue.State: the state.
func boardQueueState(t *testing.T, st *playback.State, height int) *queue.State {
	t.Helper()

	state := queue.New(queue.Deps{Ctrl: nil, Call: nil, Gone: nil})
	state.Resize(height)
	state.Open(st)

	for range designtest.QueueCursor - designtest.QueuePlaying {
		_, handled := state.Key("down", st)
		require.True(t, handled)
	}

	return state
}

// queueBoardMarks returns the marks of the Queue board: Black Milk, Glory Box and Kelly Watch
// the Stars are favorites.
//
// Parameters:
//   - st: the board's playback state.
//
// Returns:
//   - *favoriteMarks: the marks.
func queueBoardMarks(st *playback.State) *favoriteMarks {
	marks := &favoriteMarks{
		known: nil, asked: nil, gen: 0,
		playing: playingMark{source: "", ref: "", gen: 0, asking: false, favorite: false},
	}

	for _, entry := range st.Queue {
		if slices.Contains(designtest.QueueFavorites, entry.Item.Title) {
			marks.set(trackMark(entry.Item.Source, entry.Item.Ref), true)
		}
	}

	return marks
}

// TestQueueZones covers the Queue view: a click selects an entry, the wheel moves the cursor, a
// double-click plays an entry, and the toolbar's buttons shuffle the entries up next, change the
// repeat mode and clear the queue, as their keys do.
func TestQueueZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "≡ Queue", 0)
	require.Equal(t, tabQueue, r.m.view.tab)

	r.clickText(t, "Black Milk", 0)
	assert.Equal(t, 2, r.m.view.queue.Position(&r.m.state))

	col, row := r.cellOf(t, "Black Milk", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, 3, r.m.view.queue.Position(&r.m.state))

	mock.InOrder(
		r.ctrl.EXPECT().Jump(mock.Anything, uint64(5)).Return(nil).Once(),
		r.ctrl.EXPECT().Reshuffle(mock.Anything).Return(nil).Once(),
		r.ctrl.EXPECT().SetRepeat(mock.Anything, playback.RepeatOne).Return(nil).Once(),
		r.ctrl.EXPECT().Clear(mock.Anything).Return(nil).Once(),
	)

	col, row = r.cellOf(t, "Group Four", 0)
	r.doubleClick(t, col, row)

	r.clickText(t, style.GlyphShuffle+" Shuffle", 0)
	r.clickText(t, style.GlyphRepeat+" Repeat", 0)
	r.clickText(t, " Clear ", 0)
}
