// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestDetailEditKeys covers the keys of one of the user's own playlists' detail.
//
// J and K move the entry under the cursor down and up with the cursor, unless it is last or first.
// x removes it at once. e asks to rename the playlist, and X asks before deleting it. Each change
// runs as an edit, whose outcome is delivered to the view.
func TestDetailEditKeys(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, playliststest.OwnCursor)
	edited := []tea.Msg{EditedMsg{Err: nil}}
	late := playlistRow(&playliststest.OwnPlaylistRows()[playliststest.OwnCursor])

	cmd, ok := r.d.detailKey(keymap.MoveDown)
	assert.True(t, ok)
	assert.Equal(t, edited, settled(t, cmd), "the view lands its change")
	assert.Equal(t, 1, r.d.list.Pos.Cursor, "the cursor moves with the entry")

	cmd, _ = r.d.detailKey(keymap.MoveUp)
	assert.Equal(t, edited, settled(t, cmd), "the view lands its change")
	assert.Equal(t, 0, r.d.list.Pos.Cursor)

	cmd, ok = r.d.detailKey(keymap.MoveUp)
	assert.True(t, ok)
	assert.Empty(t, settled(t, cmd), "the first entry moves no higher")

	r.d.list.Pos.Cursor = playliststest.LateNightTracks - 1
	cmd, _ = r.d.detailKey(keymap.MoveDown)
	assert.Empty(t, settled(t, cmd), "the last entry moves no lower")
	assert.Equal(t, []string{"Late Night 0 1", "Late Night 1 0"}, r.lib.Moved)

	r.d.list.Pos.Cursor = 3
	cmd, _ = r.d.detailKey(keymap.Remove)
	assert.Equal(t, edited, settled(t, cmd), "the view lands its change")
	assert.Equal(t, []string{"Late Night [3]"}, r.lib.Removed)

	cmd, _ = r.d.detailKey(keymap.Edit)
	assert.Equal(t, []tea.Msg{ask.RenamePlaylistMsg{Name: "Late Night"}}, settled(t, cmd))

	for _, key := range []string{keymap.DeletePlaylist, keymap.DeletePlaylistShift} {
		cmd, _ = r.d.detailKey(key)
		assert.Equal(t, []tea.Msg{deleteAskedMsg{playlist: late}}, settled(t, cmd), key)
	}

	_, ok = r.d.editKey("q")
	assert.False(t, ok, "other keys are the open's own")

	r.d.list.Pos.Cursor = playliststest.LateNightTracks
	assert.Nil(t, r.d.editEntry(nil), "the cursor is on no entry")
}

// TestDetailEditPicked covers the edit keys on the entries the user picked in one of the user's
// playlists: x removes them all at once and drops them, and J moves the entry under the cursor and
// drops the entries picked, whose places move.
func TestDetailEditPicked(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, playliststest.OwnCursor)
	edited := []tea.Msg{EditedMsg{Err: nil}}

	r.d.list.SelectAt(1)
	r.d.list.SelectAt(3)

	cmd, ok := r.d.Key(keymap.Remove)
	assert.True(t, ok)
	assert.Equal(t, edited, settled(t, cmd))
	assert.Equal(t, []string{"Late Night [1 3]"}, r.lib.Removed)
	assert.Nil(t, r.d.Picked())

	r.d.list.SelectAt(2)

	cmd, _ = r.d.Key(keymap.MoveDown)
	assert.Equal(t, edited, settled(t, cmd))
	assert.Nil(t, r.d.Picked(), "a move drops the entries picked")
}

// TestWrapped covers an error wrapped with what failed, and no error left as none.
func TestWrapped(t *testing.T) {
	t.Parallel()

	require.NoError(t, wrapped("rename playlist", nil))
	require.ErrorIs(t, wrapped("rename playlist", playlists.ErrExists), playlists.ErrExists)
	assert.Equal(t, "rename playlist: refused", wrapped("rename playlist", errRefused).Error())
}
