// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestListLand covers landed tracks, which the list copies with the cursor kept on a track. It
// also covers a failure.
func TestListLand(t *testing.T) {
	t.Parallel()

	tracks := designtest.DetailTracks()
	list := List{Pos: paging.Position{Cursor: 20, Offset: 0}}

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

	list := List{Err: errDetailGone, Tracks: designtest.DetailTracks(), Pos: paging.Position{Cursor: 4, Offset: 2}, Gen: 1}

	list.Start(3)

	assert.Equal(t, List{Gen: 3}, list)
}

// TestListMoveAndPoint covers the movement keys, a key that moves nothing, and a click.
func TestListMoveAndPoint(t *testing.T) {
	t.Parallel()

	list := List{Tracks: designtest.DetailTracks(), Rows: 4, Loaded: true}

	assert.True(t, list.Move(keymap.Down))
	assert.Equal(t, 1, list.Pos.Cursor)
	assert.False(t, list.Move(keymap.Enter))
	assert.Equal(t, 1, list.Pos.Cursor)

	list.Point(9)
	assert.Equal(t, paging.Position{Cursor: 9, Offset: 6}, list.Pos)
}

// TestTrackRows covers how many tracks fit in panels of the board's height and lower.
func TestTrackRows(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 15, TrackRows(designtest.DetailPanel().Height))
	assert.Equal(t, 1, TrackRows(15))
	assert.Equal(t, 0, TrackRows(14))
	assert.Equal(t, 0, TrackRows(3))
}

// TestListResize covers the list fitting a panel's height, scrolled to keep the cursor in view.
func TestListResize(t *testing.T) {
	t.Parallel()

	list := List{Tracks: make([]catalog.Track, 30), Pos: paging.Position{Cursor: 20, Offset: 0}}
	list.Resize(29)

	assert.Equal(t, TrackRows(29), list.Rows)
	assert.Equal(t, 20-list.Rows+1, list.Pos.Offset, "the cursor's track shows at the bottom")
}

// errDetailGone is the failure the tests give a list's tracks.
var errDetailGone = errors.New("detail gone")
