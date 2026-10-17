// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// upNextTitleInset is how far the Up next panel's titles start from the inside of its left
// border, from the 200x50 board.
const upNextTitleInset = 3

// longQueue returns a playing queue of n three-minute tracks with the entry at current playing.
func longQueue(n, current int) playback.State {
	st := playback.State{Volume: 1, Status: playback.StatusPlaying}
	for i := range n {
		st.Queue = append(st.Queue, playback.Entry{ID: uint64(i + 1), Item: playback.Item{
			Title: "Track " + strconv.Itoa(i+1), Duration: mmss(3, 0),
		}})
	}

	st.Current = st.Queue[current].ID

	return st
}

// TestUpNextPanelMouse covers the Up next panel of a 200-column window: a click on an entry
// plays nothing, a double-click plays it as the Queue view's rows do, and the wheel scrolls the
// entries of a queue longer than the panel a row a step.
func TestUpNextPanelMouse(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 200, 50)
	panel := 200 - upNextWidth
	next := r.m.state.UpNext()

	// The panel lists the queue from its first entry, the current one, so Black Milk is third.
	col, row := r.cellIn(t, "Black Milk", fullTop+3, panel)
	r.click(t, col, row)

	r.ctrl.EXPECT().Jump(mock.Anything, next[1].ID).Return(nil).Once()
	r.doubleClick(t, col, row)

	long := longQueue(80, 40)
	drain(t, r.m, send(r.m, stateMsg(long)))

	top := r.rows()[fullTop+1]
	require.Contains(t, top, "Track 36", "the panel follows the current entry")

	r.wheel(t, panel+upNextTitleInset+1, fullTop+1, tea.MouseWheelDown)
	assert.Contains(t, r.rows()[fullTop+1], "Track 37")

	r.wheel(t, panel+upNextTitleInset+1, fullTop+1, tea.MouseWheelUp)
	r.wheel(t, panel+upNextTitleInset+1, fullTop+1, tea.MouseWheelUp)
	assert.Contains(t, r.rows()[fullTop+1], "Track 35")
}

// TestNowViewUpNextMouse covers the Now playing view's up next list: a double-click on an entry
// plays it, as the Queue view's rows do.
func TestNowViewUpNextMouse(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	drain(t, r.m, send(r.m, keyRune('o')))
	require.True(t, r.m.view.nowPlaying.open)

	next := r.m.state.UpNext()
	col, row := r.cellIn(t, "Black Milk", fullTop+nowViewUpNextRow+3, sidebarWidth+nowViewInfoCol)

	r.ctrl.EXPECT().Jump(mock.Anything, next[1].ID).Return(nil).Once()
	r.doubleClick(t, col, row)
}

// TestNowPlayingViewUpNextZones covers the zones of the up next entries: each entry's row from
// the info column to the text's end holds the entry's ID, so a double-click plays it, and the
// rows around the list hold none.
func TestNowPlayingViewUpNextZones(t *testing.T) {
	t.Parallel()

	st := nowViewState()
	zones := nowViewCanvas(t, nowViewBoardWidth, nowViewBoardHeight, &st).Zones()
	next := st.UpNext()

	require.Len(t, zones, nowViewUpNextMax)

	for i := range nowViewUpNextMax {
		zone, ok := zones.At(nowViewTextCol, 15+i)
		require.True(t, ok, "entry %d", i+1)
		assert.Equal(t, upNextEntryZone{id: next[i].ID}, zone.Tag)
		assert.Equal(t, nowViewBoardWidth-nowViewTextCol-style.BorderCells, zone.Width, "entry %d", i+1)
	}

	for _, row := range []int{14, 21} {
		_, ok := zones.At(nowViewTextCol, row)
		assert.False(t, ok, "row %d", row)
	}
}
