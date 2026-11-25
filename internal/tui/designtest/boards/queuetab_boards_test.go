// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/marks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	queueview "github.com/nicholas-fedor/gofi/internal/tui/panel/queue"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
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
//   - *queueview.State: the state.
func boardQueueState(t *testing.T, st *playback.State, height int) *queueview.State {
	t.Helper()

	state := queueview.New(&panelview.Runtime{
		Player: nil, Call: nil, State: func() *playback.State { return st }, Gone: nil,
	})
	state.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: height})
	state.Open()

	for range designtest.QueueCursor - designtest.QueuePlaying {
		_, handled := state.Key("down", "")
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
//   - marks.Marks: the marks.
func queueBoardMarks(st *playback.State) marks.Marks {
	favs := marks.New()

	for _, entry := range st.Queue {
		if slices.Contains(designtest.QueueFavorites, entry.Item.Title) {
			favs.Set(favorites.TrackKey(entry.Item.Source, entry.Item.Ref), true)
		}
	}

	return favs
}
