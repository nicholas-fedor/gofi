// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/confirm"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/playlistname"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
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

// detailTitles returns the titles of the tracks of the Playlists view's detail, in order.
func detailTitles(r *listsRig) []string {
	var titles []string

	for track := range r.m.view.lists.Tracks() {
		titles = append(titles, track.Title)
	}

	return titles
}

// TestNewPlaylist covers n on the list of gofi's own playlists and enter on the row that creates
// one. Both open the New playlist dialog over the panel. An empty name is refused, and a name taken
// says so. A new name creates the playlist, which the list shows.
func TestNewPlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.playlist(t, "Late Night")
	r.openOwnLists(t)

	r.key(t, "n")
	dialog, ok := r.m.view.dialog.(*playlistname.Dialog)
	require.True(t, ok)
	assert.Equal(t, playlistname.NewTitle, dialog.Title())

	r.key(t, keymap.Enter)
	assert.Equal(t, status.MissingCopy+status.NameWhatCopy, dialog.Status().Text)

	typeText(t, r, "late night")
	r.key(t, keymap.Enter)
	assert.Equal(t, status.NameTakenCopy, dialog.Status().Text, "a name another playlist has in any case is taken")

	r.key(t, keymap.Esc)
	assert.Nil(t, r.m.view.dialog)

	for range 3 {
		r.key(t, keymap.Down)
	}

	require.Equal(t, 3, r.m.view.lists.Cursor(), "the cursor is on the row that creates a playlist")
	r.key(t, keymap.Enter)

	typeText(t, r, "Trip Hop")
	r.key(t, keymap.Enter)

	assert.Nil(t, r.m.view.dialog)
	assert.Equal(t, []string{"Late Night", "Trip Hop"}, ownNames(t, r))
	assert.Contains(t, plainFrame(r.m), "Trip Hop")
}

// TestRenameDeletePlaylist covers e and x on the list of gofi's own playlists. Rename playlist
// opens on the playlist's name. Delete asks with its count and length first. Favorites keeps its
// name and stays.
func TestRenameDeletePlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.playlist(t, "Late Night", playback.ItemOf(localTrack("Angel")))
	r.openOwnLists(t)

	r.key(t, "e")
	assert.Nil(t, r.m.view.dialog, "Favorites keeps its name")

	r.key(t, "x")
	assert.Nil(t, r.m.view.dialog, "Favorites stays")

	r.key(t, keymap.Down)
	r.key(t, keymap.Down)
	r.key(t, "e")

	dialog, ok := r.m.view.dialog.(*playlistname.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Late Night", dialog.Name())

	typeText(t, r, " 2")
	r.key(t, keymap.Enter)
	assert.Equal(t, []string{"Late Night 2"}, ownNames(t, r))

	r.key(t, "x")

	confirm, ok := r.m.view.dialog.(confirmdialog.Panel)
	require.True(t, ok)
	assert.Equal(t, deleteCopy+" Late Night 2", confirm.Title())
	assert.Equal(t, "1 track · 5 min", confirm.Lines()[0].Text)

	r.key(t, keymap.Confirm)
	assert.Empty(t, ownNames(t, r))
	assert.NotContains(t, plainFrame(r.m), "Late Night 2")
}

// TestEditOwnPlaylist covers the keys of a gofi playlist's detail. J and K move the entry under the
// cursor down and up with the cursor. x removes it at once. e renames the playlist. X asks before
// deleting it, which closes the detail.
func TestEditOwnPlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.playlist(t, "Late Night", playback.ItemOf(localTrack("Angel")), playback.ItemOf(localTrack("Teardrop")),
		playback.ItemOf(localTrack("Exchange")))
	r.openOwnLists(t)
	r.key(t, keymap.Down)
	r.key(t, keymap.Down)
	r.key(t, keymap.Enter)

	require.True(t, r.m.view.lists.Detailed())
	assert.Contains(t, plainFrame(r.m), "e rename · x remove · J/K move · X delete · esc back")

	r.key(t, keymap.MoveDown)
	assert.Equal(t, "Angel", focusedTrack(t, r.m).Title, "the cursor moves with the entry")
	assert.Equal(t, []string{"Teardrop", "Angel", "Exchange"}, detailTitles(r))

	r.key(t, keymap.MoveUp)
	assert.Equal(t, []string{"Angel", "Teardrop", "Exchange"}, detailTitles(r))

	r.key(t, keymap.MoveUp)
	assert.Equal(t, "Angel", focusedTrack(t, r.m).Title, "the first entry moves no higher")

	r.key(t, "x")
	assert.Equal(t, []string{"Teardrop", "Exchange"}, detailTitles(r))

	r.key(t, "e")
	require.IsType(t, &playlistname.Dialog{}, r.m.view.dialog)
	r.key(t, keymap.Esc)

	r.key(t, "X")
	require.IsType(t, confirmdialog.Panel{}, r.m.view.dialog)
	r.key(t, keymap.Confirm)

	assert.False(t, r.m.view.lists.Detailed(), "a deleted playlist's detail closes")
	assert.Empty(t, ownNames(t, r))
}

// TestEditFails covers a change to gofi's own playlists that does not go through, which the
// Playlists view asks the TUI to toast. It also covers wrapped, which leaves no error as none.
func TestEditFails(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.openOwnLists(t)

	bad := media.Album{Source: source.PlaylistsKey, Ref: "late-night", Title: "Late Night"}

	drain(t, r.m, r.m.view.lists.Delete(&bad))
	assert.Contains(t, toastTitles(r.m), "Could not change playlist | "+toast.LogBody)

	require.NoError(t, wrapped("rename playlist", nil))
	require.ErrorIs(t, wrapped("rename playlist", playlists.ErrExists), playlists.ErrExists)
}
