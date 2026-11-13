// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// viewKey hands a key press to the view before the global keys, and returns whether it took it
// and the messages its command delivers once they settle.
func viewKey(t *testing.T, r *rig, key string) (bool, []tea.Msg) {
	t.Helper()

	cmd, ok := r.s.viewKey(key)

	return ok, settle(t, r.s, cmd)
}

// TestListEditKeys covers the keys that edit gofi's own playlists on the list. n, and enter on the
// row that creates a playlist, ask for the New playlist dialog. e asks for the Rename playlist
// dialog of the playlist under the cursor, and x for the dialog that asks before it is deleted.
// Favorites keeps its name and stays. The keys are left alone on another source, while a detail
// shows, and while gofi keeps no playlists.
func TestListEditKeys(t *testing.T) {
	t.Parallel()

	r, _, _ := ownRig(t)

	for _, key := range []string{keymap.Edit, keymap.Remove} {
		ok, msgs := viewKey(t, r, key)
		assert.True(t, ok, key)
		assert.Empty(t, msgs, "Favorites keeps its name and stays")
	}

	ok, msgs := viewKey(t, r, keymap.New)
	assert.True(t, ok)
	assert.Equal(t, []tea.Msg{panel.NewPlaylistMsg{Then: nil}}, msgs)

	r.s.playlists.Point(playliststest.OwnCursor)
	late := AlbumOf(&playliststest.OwnPlaylistRows()[playliststest.OwnCursor])

	_, msgs = viewKey(t, r, keymap.Edit)
	assert.Equal(t, []tea.Msg{panel.RenamePlaylistMsg{Name: "Late Night"}}, msgs)

	_, msgs = viewKey(t, r, keymap.Remove)
	assertDeleteAsk(t, msgs, &late)

	r.s.playlists.Point(playliststest.OwnRows)
	require.True(t, r.s.creating())

	cmd, ok := r.s.Key(keymap.Enter, "")
	assert.True(t, ok)
	assert.Equal(t, []tea.Msg{panel.NewPlaylistMsg{Then: nil}}, settle(t, r.s, cmd))

	_, ok = r.s.listKey("q")
	assert.False(t, ok, "other keys are not the list's edits")

	r.s.deps.Library = nil
	_, ok = r.s.listKey(keymap.New)
	assert.False(t, ok, "gofi keeps no playlists")

	other := newRig(t, ownLibrary(), youtubeSource(youtubeLister()))
	other.open(t)

	_, ok = other.s.listKey(keymap.New)
	assert.False(t, ok, "YouTube's playlists are not gofi's to edit")
}

// TestDetailEditKeys covers the keys of one of the user's own playlists' detail. J and K move the
// entry under the cursor down and up with the cursor, unless it is last or first. x removes it at
// once. e asks to rename the playlist, and X asks before deleting it. The view lands each change.
func TestDetailEditKeys(t *testing.T) {
	t.Parallel()

	r, _, lib := ownRig(t)
	r.openAt(t, playliststest.OwnCursor)

	late := AlbumOf(&playliststest.OwnPlaylistRows()[playliststest.OwnCursor])

	ok, msgs := viewKey(t, r, keymap.MoveDown)
	assert.True(t, ok)
	assert.Empty(t, msgs, "the view lands its change")
	assert.Equal(t, 1, r.s.detail.list.Pos.Cursor, "the cursor moves with the entry")

	_, msgs = viewKey(t, r, keymap.MoveUp)
	assert.Empty(t, msgs, "the view lands its change")
	assert.Equal(t, 0, r.s.detail.list.Pos.Cursor)

	ok, msgs = viewKey(t, r, keymap.MoveUp)
	assert.True(t, ok)
	assert.Empty(t, msgs, "the first entry moves no higher")

	r.s.detail.list.Pos.Cursor = playliststest.LateNightTracks - 1
	_, msgs = viewKey(t, r, keymap.MoveDown)
	assert.Empty(t, msgs, "the last entry moves no lower")
	assert.Equal(t, []string{"Late Night 0 1", "Late Night 1 0"}, lib.Moved)

	r.s.detail.list.Pos.Cursor = 3
	_, msgs = viewKey(t, r, keymap.Remove)
	assert.Empty(t, msgs, "the view lands its change")
	assert.Equal(t, []string{"Late Night [3]"}, lib.Removed)

	_, msgs = viewKey(t, r, keymap.Edit)
	assert.Equal(t, []tea.Msg{panel.RenamePlaylistMsg{Name: "Late Night"}}, msgs)

	for _, key := range []string{keymap.DeletePlaylist, keymap.DeletePlaylistShift} {
		_, msgs = viewKey(t, r, key)
		assertDeleteAsk(t, msgs, &late)
	}

	_, ok = r.s.editKey("q")
	assert.False(t, ok, "other keys are the open's own")

	r.s.detail.list.Pos.Cursor = playliststest.LateNightTracks
	assert.Nil(t, r.s.editEntry(nil), "the cursor is on no entry")
}

// TestDelete covers deleting one of gofi's own playlists as the dialog that asks first confirms,
// by the ID and count of the row it showed. It covers the failure, a row whose ref is no ID, and
// nothing while gofi keeps no playlists.
func TestDelete(t *testing.T) {
	t.Parallel()

	r, _, lib := ownRig(t)
	row := AlbumOf(&playliststest.OwnPlaylistRows()[playliststest.OwnCursor])

	assert.Empty(t, settle(t, r.s, r.s.Delete(&row)), "the view lands its change")
	assert.Equal(t, []int64{playliststest.LateNightID}, lib.Deleted)

	lib.Err = errRefused
	msgs := settle(t, r.s, r.s.Delete(&row))
	require.Len(t, msgs, 1)
	msg, ok := msgs[0].(ask.ToastMsg)
	require.True(t, ok, "a failed change asks for a toast")
	require.ErrorIs(t, msg.Err, errRefused)
	assert.Equal(t, editFailedTitle, msg.Title)

	lib.Err = nil
	bad := row
	bad.Ref = "late-night"
	msgs = settle(t, r.s, r.s.Delete(&bad))
	require.Len(t, msgs, 1)
	msg, ok = msgs[0].(ask.ToastMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, library.ErrBadRef)

	assert.Nil(t, newRig(t, nil).s.Delete(&row), "gofi keeps no playlists")
}

// TestWrapped covers an error wrapped with what failed, and no error left as none.
func TestWrapped(t *testing.T) {
	t.Parallel()

	require.NoError(t, wrapped("rename playlist", nil))
	require.ErrorIs(t, wrapped("rename playlist", playlists.ErrExists), playlists.ErrExists)
	assert.Equal(t, "rename playlist: refused", wrapped("rename playlist", errRefused).Error())
}

// assertDeleteAsk checks that msgs is the one ask before a playlist is deleted, naming the playlist
// with its track count and length.
//
// Parameters:
//   - t: the test.
//   - msgs: the messages a key sent.
//   - playlist: the playlist's row.
func assertDeleteAsk(t *testing.T, msgs []tea.Msg, playlist *catalog.Album) {
	t.Helper()

	require.Len(t, msgs, 1)

	asked, ok := msgs[0].(panel.DeletePlaylistMsg)
	require.True(t, ok)
	assert.Equal(t, playlist.Title, asked.Title)
	assert.Equal(t, format.Join(format.Tracks(playlist.Tracks), LengthText(playlist.Duration)), asked.Details)
	assert.NotNil(t, asked.Delete)
}
