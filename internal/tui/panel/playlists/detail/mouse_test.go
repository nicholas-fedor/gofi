// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestContext covers the detail's own entries of a row's context menu, which a right click of the
// row gives after it moves the cursor there:
//   - a track of another source's playlist takes Play, Add to queue, and Add playlist.
//   - a track of one of the user's playlists also takes Move up, Move down, and Remove, without
//     Move up on its first entry or Move down on its last.
//   - an album or an artist of Favorites takes Open, and a station of Favorites or of Recently
//     played takes Play.
func TestContext(t *testing.T) {
	t.Parallel()

	tracks := []menu.ContextItem{
		{Ask: nil, Label: caption.PlayLabel, Key: keymap.Enter},
		{Ask: view.PlayNextMsg{}, Label: caption.PlayNextLabel, Key: ""},
		{Ask: nil, Label: caption.AddToQueueLabel, Key: keymap.Add},
		{Ask: nil, Label: caption.AddPlaylistLabel, Key: keymap.AddAlbum},
	}
	up := menu.ContextItem{Ask: nil, Label: caption.MoveUpLabel, Key: keymap.MoveUp}
	down := menu.ContextItem{Ask: nil, Label: caption.MoveDownLabel, Key: keymap.MoveDown}
	remove := menu.ContextItem{Ask: nil, Label: caption.RemoveLabel, Key: keymap.Remove}
	open := []menu.ContextItem{{Ask: nil, Label: caption.OpenLabel, Key: keymap.Enter}}
	play := []menu.ContextItem{{Ask: nil, Label: caption.PlayLabel, Key: keymap.Enter}}

	last := playliststest.LateNightTracks - 1

	// tests lists the rows right clicked and the entries each gives.
	tests := []struct {
		rig  func(t *testing.T) *rig
		name string
		want []menu.ContextItem
		row  int
	}{
		{likedRig, "a video of Liked Music", tracks, 1},
		{ownRig, "the first entry of Late Night", append(tracks[:4:4], down, remove), 0},
		{ownRig, "an entry of Late Night", append(tracks[:4:4], up, down, remove), 1},
		{ownRig, "the last entry of Late Night", append(tracks[:4:4], up, remove), last},
		{favoritesRig, "a favorite track", tracks, 0},
		{favoritesRig, "a favorite album", open, 1},
		{favoritesRig, "a favorite station", play, 3},
		{favoritesRig, "a favorite artist", open, 4},
		{recentRig, "a station's play", play, 2},
		{changingRig, "the first track of a server playlist", append(tracks[:4:4], down, remove), 0},
		{changingRig, "the last track of a server playlist", append(tracks[:4:4], up, remove), 3},
		{smartRig, "a track of a smart playlist", tracks, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := tt.rig(t)

			own, ok := r.d.Context(detail.RowZone{Index: tt.row})
			require.True(t, ok)
			assert.Equal(t, tt.row, r.d.list.Pos.Cursor)

			row, _ := r.d.Focused()
			assert.Equal(t, view.ContextMenu{Title: row.Title(), Entries: tt.want}, own)
		})
	}
}

// changingRig returns the detail of a server playlist the user can change, with four tracks.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig: the rig.
func changingRig(t *testing.T) *rig {
	t.Helper()

	return serverRig(t, false, false, &playliststest.PlaylistEditor{Err: nil, Edits: nil})
}

// smartRig returns the detail of a smart server playlist, with four tracks.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig: the rig.
func smartRig(t *testing.T) *rig {
	t.Helper()

	return serverRig(t, true, false, &playliststest.PlaylistEditor{Err: nil, Edits: nil})
}

// TestPickRows covers clicks with ctrl or shift held on rows, the menu of a row picked, and a plain
// click.
//
// The first pick the rows. The menu is titled with their count, of favorites in Favorites, and has
// Remove on one of the user's playlists. The plain click drops them, and a zone that is no row is
// left alone.
func TestPickRows(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, playliststest.OwnCursor)

	require.True(t, r.d.Pick(detail.RowZone{Index: 1}, view.PickOne))
	require.True(t, r.d.Pick(detail.RowZone{Index: 3}, view.PickRange))
	assert.False(t, r.d.Pick(detail.BackZone{}, view.PickOne))
	assert.Len(t, r.d.Picked(), 3)

	own, ok := r.d.Context(detail.RowZone{Index: 2})
	require.True(t, ok)
	assert.Equal(t, "3 tracks", own.Title)
	assert.Equal(t, append(view.PlayEntries(),
		menu.ContextItem{Ask: nil, Label: caption.RemoveLabel, Key: keymap.Remove}), own.Entries)

	_, ok = r.d.Click(detail.RowZone{Index: 0})
	require.True(t, ok)
	assert.Nil(t, r.d.Picked())

	favs := builtinRig(t, 0)
	require.True(t, favs.d.Pick(detail.RowZone{Index: 0}, view.PickOne))
	require.True(t, favs.d.Pick(detail.RowZone{Index: 1}, view.PickOne))

	own, ok = favs.d.Context(detail.RowZone{Index: 1})
	require.True(t, ok)
	assert.Equal(t, "2 favorites", own.Title)
	assert.Equal(t, view.PlayEntries(), own.Entries)

	own, ok = favs.d.Context(detail.RowZone{Index: 3})
	require.True(t, ok)
	assert.Nil(t, favs.d.Picked(), "a row not picked drops them")
	assert.NotEqual(t, "2 favorites", own.Title)
}

// TestContextZones covers right clicks on the Play button and on a row past the loaded ones, for
// which the detail has no menu.
func TestContextZones(t *testing.T) {
	t.Parallel()

	r := likedRig(t)

	_, ok := r.d.Context(detail.PlayZone{Shuffle: false})
	assert.False(t, ok, "the Play button")

	_, ok = r.d.Context(detail.RowZone{Index: len(r.d.list.Tracks)})
	assert.False(t, ok, "no loaded row")
}

// ownRig returns Late Night's detail.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig: the rig.
func ownRig(t *testing.T) *rig {
	t.Helper()

	return builtinRig(t, playliststest.OwnCursor)
}

// favoritesRig returns the Favorites detail.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig: the rig.
func favoritesRig(t *testing.T) *rig {
	t.Helper()

	return builtinRig(t, 0)
}

// recentRig returns the Recently played detail.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig: the rig.
func recentRig(t *testing.T) *rig {
	t.Helper()

	return builtinRig(t, 1)
}

// TestCursorZone covers the zone the menu key opens a menu at, which is the row under the cursor,
// or none past the loaded rows.
func TestCursorZone(t *testing.T) {
	t.Parallel()

	r := likedRig(t)
	r.d.list.Point(2)

	assert.Equal(t, detail.RowZone{Index: 2}, r.d.CursorZone())

	r.d.list.Pos.Cursor = len(r.d.list.Tracks)
	assert.Nil(t, r.d.CursorZone())
}
