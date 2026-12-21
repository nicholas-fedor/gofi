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
// x removes it at once, e asks to rename the playlist, and X asks before deleting it. Each change
// runs as an edit, whose outcome is delivered to the view.
func TestDetailEditKeys(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, playliststest.OwnCursor)
	edited := []tea.Msg{EditedMsg{Err: nil}}
	late := playliststest.OwnPlaylistRows()[playliststest.OwnCursor]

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

// TestDetailServerEdits covers the keys of a server playlist the user can change.
//
// J and K move the entry under the cursor to follow the track below it, or the one two above it, or
// to the start. x removes the entry under the cursor, or every entry picked. Each entry is named by
// its track and its copy of that track. e asks for the Rename playlist dialog with the server's
// rename, and X asks before the playlist is deleted.
//
// Each change goes to the source's editor.
func TestDetailServerEdits(t *testing.T) {
	t.Parallel()

	editor := &playliststest.PlaylistEditor{Err: nil, Edits: nil}
	r := serverRig(t, false, false, editor)
	edited := []tea.Msg{EditedMsg{Err: nil}}

	assert.Equal(t, editHint, detailHint(r.d), "the key line names every edit")

	cmd, ok := r.d.detailKey(keymap.MoveDown)
	assert.True(t, ok)
	assert.Equal(t, edited, settled(t, cmd), "the view lands its change")
	assert.Equal(t, 1, r.d.list.Pos.Cursor, "the cursor moves with the entry")

	r.d.list.Pos.Cursor = 2
	cmd, _ = r.d.detailKey(keymap.MoveUp)
	assert.Equal(t, edited, settled(t, cmd))

	r.d.list.Pos.Cursor = 1
	cmd, _ = r.d.detailKey(keymap.MoveUp)
	assert.Equal(t, edited, settled(t, cmd))

	r.d.list.Pos.Cursor = 0
	cmd, _ = r.d.detailKey(keymap.MoveUp)
	assert.Nil(t, cmd, "the first entry moves no higher")

	r.d.list.Pos.Cursor = 3
	cmd, _ = r.d.detailKey(keymap.MoveDown)
	assert.Nil(t, cmd, "the last entry moves no lower")

	cmd, _ = r.d.detailKey(keymap.Remove)
	assert.Equal(t, edited, settled(t, cmd))

	r.d.list.SelectAt(0)
	r.d.list.SelectAt(2)

	cmd, _ = r.d.detailKey(keymap.Remove)
	assert.Equal(t, edited, settled(t, cmd))
	assert.Zero(t, r.d.list.Selection.Len(), "the picked entries go")

	assert.Equal(t, []string{
		"move pl a@0 after b@0", "move pl a@1 after a@0", "move pl b@0 first", "remove pl c@0", "remove pl a@0,a@1",
	}, editor.Edits)

	cmd, _ = r.d.detailKey(keymap.Edit)
	msgs := settled(t, cmd)
	require.Len(t, msgs, 1)

	rename, ok := msgs[0].(ask.RenamePlaylistMsg)
	require.True(t, ok)
	assert.Equal(t, "Night", rename.Name)
	require.NotNil(t, rename.Rename, "the dialog renames the playlist on its server")
	require.NoError(t, rename.Rename(t.Context(), "Day"))
	assert.Equal(t, "rename pl Day", editor.Edits[len(editor.Edits)-1])

	cmd, _ = r.d.detailKey(keymap.DeletePlaylist)
	assert.Equal(t, []tea.Msg{deleteAskedMsg{playlist: r.d.playlist}}, settled(t, cmd))
}

// TestDetailServerRules covers what a server playlist's keys offer by what its source allows. A
// smart playlist renames and deletes but keeps its entries, a read-only one takes no edit key, and
// a source without an editor changes nothing.
func TestDetailServerRules(t *testing.T) {
	t.Parallel()

	editor := &playliststest.PlaylistEditor{Err: nil, Edits: nil}

	smart := serverRig(t, true, false, editor)
	assert.Equal(t, renameHint, detailHint(smart.d))
	assert.Len(t, smart.d.Help().Entries, 2, "rename and delete alone")

	for _, key := range []string{keymap.Remove, keymap.MoveDown, keymap.MoveUp} {
		cmd, ok := smart.d.detailKey(key)
		assert.True(t, ok, key)
		assert.Nil(t, cmd, key)
	}

	cmd, _ := smart.d.detailKey(keymap.Edit)
	assert.Len(t, settled(t, cmd), 1, "a smart playlist renames")
	assert.Empty(t, editor.Edits, "its entries stay as its rules fill them")

	readOnly := serverRig(t, false, true, editor)
	assert.Equal(t, "esc back", detailHint(readOnly.d))
	assert.Empty(t, readOnly.d.Help().Entries)

	_, ok := readOnly.d.detailKey(keymap.Edit)
	assert.False(t, ok, "a read-only playlist takes no edit key")

	none := serverRig(t, false, false, nil)
	assert.Equal(t, "esc back", detailHint(none.d), "a source without an editor changes nothing")
	assert.Nil(t, none.d.rename())
}

// TestWrapped covers an error wrapped with what failed, and no error left as none.
func TestWrapped(t *testing.T) {
	t.Parallel()

	require.NoError(t, wrapped("rename playlist", nil))
	require.ErrorIs(t, wrapped("rename playlist", playlists.ErrExists), playlists.ErrExists)
	assert.Equal(t, "rename playlist: refused", wrapped("rename playlist", errRefused).Error())
}
