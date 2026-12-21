// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestListLand covers landed tracks, which the list copies with the cursor kept on a track, and a
// failure.
func TestListLand(t *testing.T) {
	t.Parallel()

	tracks := library.DetailTracks()
	list := List{Pos: paging.Position{Cursor: 20, Offset: 0, Free: false}}

	list.Land(tracks, nil)

	assert.True(t, list.Loaded)
	assert.Equal(t, 10, list.Pos.Cursor, "the cursor stays on the last track")

	tracks[0].Title = "changed"
	assert.Equal(t, "Angel", list.Tracks[0].Title, "the list keeps its own copy")

	list.Land(nil, errDetailGone)

	assert.False(t, list.Loaded)
	require.ErrorIs(t, list.Err, errDetailGone)
	assert.Equal(t, 0, list.Pos.Cursor)
}

// TestListStart covers a new request dropping the tracks and the cursor for its generation.
func TestListStart(t *testing.T) {
	t.Parallel()

	list := List{Err: errDetailGone, Tracks: library.DetailTracks(), Pos: paging.Position{Cursor: 4, Offset: 2, Free: false}, Gen: 1}

	list.Start(3)

	assert.Equal(t, List{Gen: 3}, list)
}

// TestListMoveAndPoint covers the movement keys, a key that moves nothing, and a click.
func TestListMoveAndPoint(t *testing.T) {
	t.Parallel()

	list := List{Tracks: library.DetailTracks(), Rows: 4, Loaded: true}

	assert.True(t, list.Move(keymap.Down))
	assert.Equal(t, 1, list.Pos.Cursor)
	assert.False(t, list.Move(keymap.Enter))
	assert.Equal(t, 1, list.Pos.Cursor)

	list.Point(9)
	assert.Equal(t, paging.Position{Cursor: 9, Offset: 6, Free: false}, list.Pos)
}

// TestListDoubleClick covers a double-click on a track row, which points at the track and plays
// from it, and one on another zone, which the list does not take.
func TestListDoubleClick(t *testing.T) {
	t.Parallel()

	list := List{Tracks: library.DetailTracks(), Rows: 4, Loaded: true}
	plays := 0
	play := func() tea.Cmd {
		plays++

		return func() tea.Msg { return nil }
	}

	cmd, ok := list.DoubleClick(RowZone{Index: 2}, play)
	require.True(t, ok)
	assert.NotNil(t, cmd)
	assert.Equal(t, 2, list.Pos.Cursor)
	assert.Equal(t, 1, plays)

	cmd, ok = list.DoubleClick(BackZone{}, play)
	assert.False(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 1, plays, "another zone plays nothing")
}

// TestTrackRows covers how many tracks fit in panels of the board's height and lower.
func TestTrackRows(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 15, TrackRows(library.DetailPanel().Height))
	assert.Equal(t, 1, TrackRows(15))
	assert.Equal(t, 0, TrackRows(14))
	assert.Equal(t, 0, TrackRows(3))
}

// TestListResize covers the list fitting a panel's height, scrolled to keep the cursor in view.
func TestListResize(t *testing.T) {
	t.Parallel()

	list := List{Tracks: make([]catalog.Track, 30), Pos: paging.Position{Cursor: 20, Offset: 0, Free: false}}
	list.Resize(29)

	assert.Equal(t, TrackRows(29), list.Rows)
	assert.Equal(t, 20-list.Rows+1, list.Pos.Offset, "the cursor's track shows at the bottom")
}

// errDetailGone is the failure the tests give a list's tracks.
var errDetailGone = errors.New("detail gone")

// TestListScrollTo covers a press or a drag on the detail's scrollbar and the window of another
// bar.
//
// The first shows the window it scrolls to with the cursor left on its track, and the list does not
// take the second. The wheel scrolls the window 3 rows, and a key's move brings the cursor back
// into view.
func TestListScrollTo(t *testing.T) {
	t.Parallel()

	list := List{Tracks: library.DetailTracks(), Rows: 4, Loaded: true}
	list.Point(1)

	assert.True(t, list.ScrollTo(scrollbar.To{ID: barID{}, First: 5, Visible: 4}))
	assert.Equal(t, paging.Position{Cursor: 1, Offset: 5, Free: true}, list.Pos)

	assert.False(t, list.ScrollTo(scrollbar.To{ID: "other", First: 0, Visible: 4}))
	assert.Equal(t, paging.Position{Cursor: 1, Offset: 5, Free: true}, list.Pos)

	list.Wheel(keymap.Up)
	assert.Equal(t, paging.Position{Cursor: 1, Offset: 2, Free: true}, list.Pos, "3 rows up")

	list.Move(keymap.Down)
	assert.Equal(t, paging.Position{Cursor: 2, Offset: 2, Free: false}, list.Pos, "the cursor shows again")
}

// TestListTotals covers these totals:
//   - an album's own count until its tracks load and then the loaded count.
//   - its own length, or the sum of its tracks' lengths when the source reports none.
func TestListTotals(t *testing.T) {
	t.Parallel()

	album := library.DetailAlbum()
	list := List{}

	count, length := list.Totals(album.Tracks, album.Duration)
	assert.Equal(t, 11, count)
	assert.Equal(t, designtest.MinSec(63, 23), length)

	count, _ = list.Totals(0, 0)
	assert.Equal(t, -1, count, "the count stays unknown until the tracks load")

	list = List{Tracks: library.DetailTracks()[:2], Loaded: true}

	count, length = list.Totals(0, 0)
	assert.Equal(t, 2, count)
	assert.Equal(t, designtest.MinSec(11, 16), length)
}
