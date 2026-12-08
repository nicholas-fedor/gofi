// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestListKeys covers the keys of the list.
//
// The list keys move the cursor and load the pages it moves to. Enter opens the detail of the
// playlist under the cursor. The view toggle key shows the grid, whose keys move between its cards.
// The detail takes the keys while it shows, and esc closes it.
func TestListKeys(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	cmd, ok := r.s.Key(keymap.Down, "")
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 1, r.s.playlists.Cursor())

	_, ok = r.s.viewKey(keymap.Down)
	assert.False(t, ok, "the list's keys come after the global keys")

	ok, _ = viewKey(t, r, keymap.ViewToggle)
	assert.True(t, ok)
	require.True(t, r.s.grid.On())

	ok, _ = viewKey(t, r, keymap.Right)
	assert.True(t, ok)
	assert.Equal(t, 2, r.s.playlists.Cursor(), "the grid moves between its cards")

	cmd, ok = r.s.Key(keymap.Enter, "")
	assert.True(t, ok)
	settle(t, r.s, cmd)
	require.True(t, r.s.detailed())

	_, ok = r.s.gridKey(keymap.ViewToggle)
	assert.False(t, ok, "the open takes the keys")

	_, ok = r.s.Key(keymap.Select, "")
	require.True(t, ok)
	require.Len(t, r.s.Picked(), 1, "t picks the track under the cursor")

	cmd, ok = r.s.Key(keymap.Esc, "")
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.True(t, r.s.detailed(), "esc drops the tracks picked first")
	assert.Nil(t, r.s.Picked())

	cmd, ok = r.s.Key(keymap.Esc, "")
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, r.s.detailed(), "esc closes the detail")
}

// TestRefreshKey covers ctrl+r refreshing the view's own source, which drops what its browser keeps
// and lists it again, in place of the active source the TUI would refresh.
func TestRefreshKey(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	cmd, ok := r.s.Key(keymap.Refresh, "")
	require.True(t, ok)
	assert.NotNil(t, cmd)
	assert.Equal(t, []string{accounts.YouTubeKey}, r.lineup.refreshed)
}

// TestAddFromList covers a and A on the list, which add the tracks of the playlist under the cursor
// under the lineup's generation.
//
// Each add records the playlist as where the tracks were queued from. The keys add nothing on a
// row still loading or once the source is gone.
func TestAddFromList(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))
	row := playliststest.YouTubePlaylistRows()[1]
	items := queue.OfList(lister.Tracks, catalog.Origin{Source: row.Source, Ref: row.Ref})

	r.ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Twice()

	r.open(t)
	r.s.playlists.Point(1)

	for _, key := range []string{keymap.Add, keymap.AddAlbumShift} {
		cmd, ok := r.s.Key(key, "")
		require.True(t, ok)
		assert.Equal(t, []any{loadedMsg{err: nil, actErr: nil, key: accounts.YouTubeKey, gen: lineupGen}},
			toAny(settle(t, r.s, cmd)))
	}

	assert.Equal(t, []string{row.Ref, row.Ref}, lister.Asked, "a loads the playlist under the cursor")

	r.s.playlists.Window.Reset()
	assert.Nil(t, r.s.withPlaylist(nil), "the cursor is on no loaded playlist")

	r.listed = nil
	assert.Nil(t, r.s.withPlaylist(nil), "the source is gone")
}

// TestLoadFrom covers loading a playlist's tracks for any view.
//
// A source with no playlists loads nothing. gofi's own playlists load the entries that can still
// play. Their built-in lists load through the source like any other playlist.
func TestLoadFrom(t *testing.T) {
	t.Parallel()

	lister, lib := ownLister(), ownLibrary()
	r := newRig(t, lib, ownSource(lister))

	var acted []queue.Item

	act := func(_ context.Context, items []queue.Item) error {
		acted = items

		return nil
	}

	assert.Nil(t, r.s.loadFrom(&listedSource{Key: source.LocalKey, Name: "Local"}, &catalog.Playlist{Ref: "x"}, act))

	src := ownSource(lister)
	late := catalog.Playlist{Source: source.PlaylistsKey, Ref: library.Ref(playliststest.LateNightID)}
	settle(t, r.s, r.s.loadFrom(&src, &late, act))

	want, _, err := lib.Items(t.Context(), playliststest.LateNightID)
	require.NoError(t, err)
	assert.Equal(t, want, acted)
	assert.Empty(t, lister.Asked, "gofi's own playlist loads from the library")

	lister.Tracks = playliststest.LikedTracks()[:2]
	favorites := catalog.Playlist{Source: source.PlaylistsKey, Ref: library.FavoritesRef}
	settle(t, r.s, r.s.loadFrom(&src, &favorites, act))
	assert.Equal(t, []string{library.FavoritesRef}, lister.Asked)
	assert.Equal(t, queue.OfList(lister.Tracks, catalog.Origin{Source: source.PlaylistsKey, Ref: library.FavoritesRef}), acted)
}

// TestOwn covers gofi's own playlists found for their source alone, and none while gofi keeps
// none.
func TestOwn(t *testing.T) {
	t.Parallel()

	gofiSource, youtube := ownSource(ownLister()), youtubeSource(youtubeLister())

	r := newRig(t, ownLibrary())
	assert.NotNil(t, r.s.own(&gofiSource))
	assert.Nil(t, r.s.own(&youtube))

	assert.Nil(t, newRig(t, nil).s.own(&gofiSource), "gofi keeps no playlists")
}

// TestPlaylistOrigin covers a playlist's videos queued as list items naming the playlist, and
// the playing marker those items give it.
func TestPlaylistOrigin(t *testing.T) {
	t.Parallel()

	row := catalog.Playlist{
		Source: accounts.YouTubeKey, Ref: "PL1", Title: "Running", Owner: "nick", Count: 31,
		Duration: playliststest.HMS(1, 58, 44),
		Smart:    false, ReadOnly: false,
	}

	videos := playliststest.LikedTracks()[:2]
	items := queue.OfList(videos, row.Origin())
	require.Len(t, items, 2)
	assert.Equal(t, videos[1].Ref, items[1].Ref)
	assert.Equal(t, catalog.Origin{Source: accounts.YouTubeKey, Ref: "PL1"}, items[1].From)
	assert.Equal(t, videos[1].AlbumRef, items[1].AlbumRef)
	assert.True(t, items[0].IsFrom(row.Origin()))

	other := items[0]
	other.From.Source = "youtube:6"
	assert.False(t, other.IsFrom(row.Origin()), "another account's playlist is not the one playing")
	assert.False(t, (&queue.Item{}).IsFrom((&catalog.Playlist{}).Origin()), "nothing plays from no playlist")
	own := catalog.Playlist{Source: source.PlaylistsKey, Ref: library.Ref(3)}
	assert.Equal(t, playlists.Origin(3), own.Origin())
}

// toAny returns the messages as values of any, for comparing them with a literal list.
func toAny[T any](msgs []T) []any {
	all := make([]any, 0, len(msgs))
	for _, msg := range msgs {
		all = append(all, msg)
	}

	return all
}

// viewKey hands a key press of the listing to the view before the global keys, and returns whether
// it took it and the messages its command delivers once they settle.
func viewKey(t *testing.T, r *rig, key string) (bool, []tea.Msg) {
	t.Helper()

	cmd, ok := r.s.viewKey(key)

	return ok, settle(t, r.s, cmd)
}

// TestListEditKeys covers the keys that edit gofi's own playlists on the list.
//
// n, and enter on the row that creates a playlist, ask for the New playlist dialog. e asks for the
// Rename playlist dialog of the playlist under the cursor, and x for the dialog that asks before it
// is deleted. Favorites keeps its name and stays. The keys are left alone on another source, while
// a detail shows, and while gofi keeps no playlists.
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
// asks first confirms, after which the view lists the server's playlists again. A refused delete
// raises a toast.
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
// playlist's title, track count and length.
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
