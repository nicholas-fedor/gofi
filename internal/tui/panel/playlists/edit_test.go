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
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestListEditKeys covers the keys that edit gofi's own playlists on the list.
//
// n, and enter on the row that creates a playlist, request the New playlist dialog. e asks for the
// Rename playlist dialog of the playlist under the cursor, and x for the dialog that asks before it
// is deleted.
//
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
	assert.Equal(t, []tea.Msg{ask.NewPlaylistMsg{Then: nil}}, msgs)

	r.s.playlists.Point(playliststest.OwnCursor)
	late := playliststest.OwnPlaylistRows()[playliststest.OwnCursor]

	_, msgs = viewKey(t, r, keymap.Edit)
	assert.Equal(t, []tea.Msg{ask.RenamePlaylistMsg{Name: "Late Night"}}, msgs)

	_, msgs = viewKey(t, r, keymap.Remove)
	assertDeleteAsk(t, msgs, &late)

	r.s.playlists.Point(playliststest.OwnRows)
	require.True(t, r.s.creating())

	cmd, ok := r.s.Key(keymap.Enter, "")
	assert.True(t, ok)
	assert.Equal(t, []tea.Msg{ask.NewPlaylistMsg{Then: nil}}, settle(t, r.s, cmd))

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

// TestListServerEdits covers the list's keys on a source whose playlists gofi changes.
//
// n, or enter on the row that ends the list, opens the New playlist dialog with the source's
// create. e asks for the Rename playlist dialog with the source's rename, and x for the dialog that
// asks before the playlist is deleted. A read-only playlist keeps its name and stays.
func TestListServerEdits(t *testing.T) {
	t.Parallel()

	lister := &playliststest.PlaylistLister{Listing: playliststest.ServerPlaylistRows()}
	editor := &playliststest.PlaylistEditor{Err: nil, Edits: nil}
	server := serverSource(lister)
	server.Editor = editor

	r := newRig(t, nil, server)
	r.open(t)

	ok, msgs := viewKey(t, r, keymap.New)
	assert.True(t, ok)
	require.Len(t, msgs, 1)
	created, isNew := msgs[0].(ask.NewPlaylistMsg)
	require.True(t, isNew)
	require.NotNil(t, created.Create, "the dialog creates the playlist on the server")
	require.NoError(t, created.Create(t.Context(), "Road"))

	trip := playliststest.ServerPlaylistRows()[0]

	_, msgs = viewKey(t, r, keymap.Edit)
	require.Len(t, msgs, 1)
	renamed, isRename := msgs[0].(ask.RenamePlaylistMsg)
	require.True(t, isRename)
	assert.Equal(t, trip.Title, renamed.Name)
	require.NotNil(t, renamed.Rename)
	require.NoError(t, renamed.Rename(t.Context(), "Day"))

	_, msgs = viewKey(t, r, keymap.Remove)
	assertDeleteAsk(t, msgs, &trip)

	assert.Equal(t, []string{"create Road ", "rename " + trip.Ref + " Day"}, editor.Edits)

	r.s.playlists.Point(2)

	sunday, loaded := r.s.playlists.Row(2)
	require.True(t, loaded)
	require.True(t, sunday.ReadOnly, "Sunday Morning is another user's")

	for _, key := range []string{keymap.Edit, keymap.Remove} {
		ok, msgs = viewKey(t, r, key)
		assert.True(t, ok, key)
		assert.Empty(t, msgs, "a read-only playlist keeps its name and stays")
	}

	length, _ := r.s.playlists.Length()
	r.s.playlists.Point(length)
	require.True(t, r.s.creating(), "the server's list ends with the row that creates a playlist")

	cmd, ok := r.s.Key(keymap.Enter, "")
	assert.True(t, ok)
	msgs = settle(t, r.s, cmd)
	require.Len(t, msgs, 1)
	created, isNew = msgs[0].(ask.NewPlaylistMsg)
	require.True(t, isNew)
	assert.NotNil(t, created.Create)
}

// TestDelete covers deleting one of gofi's own playlists as the dialog that asks first confirms, by
// the ID and count of the row it showed.
//
// It covers the failure, a row whose ref is no ID, and nothing while gofi keeps no playlists.
func TestDelete(t *testing.T) {
	t.Parallel()

	r, _, lib := ownRig(t)
	row := playliststest.OwnPlaylistRows()[playliststest.OwnCursor]

	assert.Empty(t, settle(t, r.s, r.s.delete(&row)), "the view lands its change")
	assert.Equal(t, []int64{playliststest.LateNightID}, lib.Deleted)

	lib.Err = errRefused
	msgs := settle(t, r.s, r.s.delete(&row))
	require.Len(t, msgs, 1)
	msg, ok := msgs[0].(ask.ToastMsg)
	require.True(t, ok, "a failed change asks for a toast")
	require.ErrorIs(t, msg.Err, errRefused)
	assert.Equal(t, editFailedTitle, msg.Title)

	lib.Err = nil
	bad := row
	bad.Ref = "late-night"
	msgs = settle(t, r.s, r.s.delete(&bad))
	require.Len(t, msgs, 1)
	msg, ok = msgs[0].(ask.ToastMsg)
	require.True(t, ok)
	require.ErrorContains(t, msg.Err, "not a playlist reference")

	assert.Nil(t, newRig(t, nil).s.delete(&row), "gofi keeps no playlists")
}

// TestDeleteServer covers deleting a server playlist through its source's editor as the dialog that
// asks first confirms, after which the view lists the server's playlists again, and a refused
// delete, which raises a toast.
func TestDeleteServer(t *testing.T) {
	t.Parallel()

	lister := &playliststest.PlaylistLister{Listing: playliststest.ServerPlaylistRows()}
	editor := &playliststest.PlaylistEditor{Err: nil, Edits: nil}
	server := serverSource(lister)
	server.Editor = editor

	r := newRig(t, nil, server)
	r.open(t)

	row := playliststest.ServerPlaylistRows()[0]
	pages := len(lister.Pages)

	assert.Empty(t, settle(t, r.s, r.s.delete(&row)), "the view lands its change")
	assert.Equal(t, []string{"delete " + row.Ref}, editor.Edits)
	assert.Greater(t, len(lister.Pages), pages, "the view lists the server again")

	editor.Err = errRefused
	msgs := settle(t, r.s, r.s.delete(&row))
	require.Len(t, msgs, 1)
	msg, ok := msgs[0].(ask.ToastMsg)
	require.True(t, ok, "a refused delete asks for a toast")
	require.ErrorIs(t, msg.Err, errRefused)
}

// assertDeleteAsk checks that the messages are the one ask before a playlist is deleted, with the
// playlist's title, track count, and length.
//
// Parameters:
//   - t: the test.
//   - msgs: the messages a key sent.
//   - playlist: the playlist's row.
func assertDeleteAsk(t *testing.T, msgs []tea.Msg, playlist *catalog.Playlist) {
	t.Helper()

	require.Len(t, msgs, 1)

	asked, ok := msgs[0].(ask.DeletePlaylistMsg)
	require.True(t, ok)
	assert.Equal(t, playlist.Title, asked.Title)
	assert.Equal(t, format.Join(format.Tracks(playlist.Count), format.Minutes(playlist.Duration)), asked.Details)
	assert.NotNil(t, asked.Delete)
}
