// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// ownNames returns the names of gofi's own playlists, in their order.
func ownNames(t *testing.T, r *listsRig) []string {
	t.Helper()

	all, err := r.own.List(t.Context())
	require.NoError(t, err)

	names := make([]string, 0, len(all))
	for i := range all {
		names = append(names, all[i].Name)
	}

	return names
}

// typeText types text into the open dialog, one key press at a time.
func typeText(t *testing.T, r *listsRig, text string) {
	t.Helper()

	for _, char := range text {
		send(r.m, keyRune(char))
	}
}

// TestNewPlaylist covers n on the list of gofi's own playlists and enter on the row that creates
// one, which open the New playlist dialog over the panel: an empty name is refused, a name taken
// says so, and a new name creates the playlist, which the list shows.
func TestNewPlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.playlist(t, "Late Night")
	r.openOwnLists(t)

	r.key(t, newPlaylistKey)
	dialog, ok := r.m.view.dialog.(*nameDialog)
	require.True(t, ok)
	assert.Equal(t, newPlaylistTitle, dialog.title)

	r.key(t, keymap.Enter)
	assert.Equal(t, status.MissingCopy+status.NameWhatCopy, dialog.status.Text)

	typeText(t, r, "late night")
	r.key(t, keymap.Enter)
	assert.Equal(t, status.NameTakenCopy, dialog.status.Text, "a name another playlist has in any case is taken")

	r.key(t, keymap.Esc)
	assert.Nil(t, r.m.view.dialog)

	r.m.view.lists.shelf.albumList.Cursor = 3
	require.True(t, r.m.view.lists.shelf.creating())
	r.key(t, keymap.Enter)

	typeText(t, r, "Trip Hop")
	r.key(t, keymap.Enter)

	assert.Nil(t, r.m.view.dialog)
	assert.Equal(t, []string{"Late Night", "Trip Hop"}, ownNames(t, r))
	assert.Contains(t, plainFrame(r.m), "Trip Hop")
}

// TestRenameDeletePlaylist covers e and x on the list of gofi's own playlists: Rename playlist
// opens on the playlist's name, Delete asks with its count and length first, and Favorites keeps
// its name and stays.
func TestRenameDeletePlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.playlist(t, "Late Night", localTrack("Angel").Item())
	r.openOwnLists(t)

	r.key(t, renamePlaylistKey)
	assert.Nil(t, r.m.view.dialog, "Favorites keeps its name")

	r.key(t, removeKey)
	assert.Nil(t, r.m.view.dialog, "Favorites stays")

	r.m.view.lists.shelf.albumList.Cursor = 2
	r.key(t, renamePlaylistKey)

	dialog, ok := r.m.view.dialog.(*nameDialog)
	require.True(t, ok)
	assert.Equal(t, "Late Night", dialog.name.Text())

	typeText(t, r, " 2")
	r.key(t, keymap.Enter)
	assert.Equal(t, []string{"Late Night 2"}, ownNames(t, r))

	r.key(t, removeKey)

	confirm, ok := r.m.view.dialog.(panelConfirm)
	require.True(t, ok)
	assert.Equal(t, deleteCopy+" Late Night 2", confirm.title)
	assert.Equal(t, "1 track · 5 min", confirm.lines[0].text)

	r.key(t, keymap.Confirm)
	assert.Empty(t, ownNames(t, r))
	assert.NotContains(t, plainFrame(r.m), "Late Night 2")
}

// TestEditOwnPlaylist covers the keys of a gofi playlist's detail: J and K move the entry under
// the cursor down and up with the cursor, x removes it at once, e renames the playlist, and X
// asks before deleting it, which closes the detail.
func TestEditOwnPlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.playlist(t, "Late Night", localTrack("Angel").Item(), localTrack("Teardrop").Item(),
		localTrack("Exchange").Item())
	r.openOwnLists(t)
	r.m.view.lists.shelf.albumList.Cursor = 2
	r.key(t, keymap.Enter)

	detail := r.m.view.lists.shelf.detail
	require.NotNil(t, detail)
	assert.Contains(t, plainFrame(r.m), ownPlaylistHint)

	r.key(t, keymap.MoveDown)
	assert.Equal(t, 1, r.m.view.lists.shelf.detail.pos.Cursor)
	assert.Equal(t, "Angel", r.m.view.lists.shelf.detail.tracks[1].Title)

	r.key(t, keymap.MoveUp)
	assert.Equal(t, 0, r.m.view.lists.shelf.detail.pos.Cursor)
	assert.Equal(t, "Angel", r.m.view.lists.shelf.detail.tracks[0].Title)

	r.key(t, keymap.MoveUp)
	assert.Equal(t, 0, r.m.view.lists.shelf.detail.pos.Cursor, "the first entry moves no higher")

	r.key(t, removeKey)
	require.Len(t, r.m.view.lists.shelf.detail.tracks, 2)
	assert.Equal(t, "Teardrop", r.m.view.lists.shelf.detail.tracks[0].Title)

	r.key(t, renamePlaylistKey)
	require.IsType(t, &nameDialog{}, r.m.view.dialog)
	r.key(t, keymap.Esc)

	r.key(t, deletePlaylistKey)
	require.IsType(t, panelConfirm{}, r.m.view.dialog)
	r.key(t, keymap.Confirm)

	assert.Nil(t, r.m.view.lists.shelf.detail, "a deleted playlist's detail closes")
	assert.Empty(t, ownNames(t, r))
}

// TestEditFails covers a change to gofi's own playlists that does not go through, which a toast
// reports, and wrapped, which leaves no error as none.
func TestEditFails(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.openOwnLists(t)

	settled(t, r.m, r.m.editPlaylists(func(context.Context) error { return playlists.ErrNoPlaylist }))
	assert.Contains(t, toastTitles(r.m), toastEditFailedTitle+" | "+toast.LogBody)

	require.NoError(t, wrapped("rename playlist", nil))
	require.ErrorIs(t, wrapped("rename playlist", playlists.ErrExists), playlists.ErrExists)
	assert.Equal(t, nameBadCopy, nameStatus(playlists.ErrBadName).Text)
	assert.Equal(t, form.ToneFailed, nameStatus(errors.New("disk full")).Tone)
}
