// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/playlistname"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// entryTitles returns the titles of the entries of one of gofi's own playlists.
func entryTitles(t *testing.T, r *listsRig, name string) []string {
	t.Helper()

	playlist, err := r.own.Find(t.Context(), name)
	require.NoError(t, err)

	items, _, err := r.own.Items(t.Context(), playlist.ID)
	require.NoError(t, err)

	titles := make([]string, 0, len(items))
	for i := range items {
		titles = append(titles, items[i].Title)
	}

	return titles
}

// TestAddToPlaylist covers P on the track under an album detail's cursor: the menu opens under the
// row on gofi's own playlists and the row that creates one, enter adds the track to the playlist
// under the cursor and says so, and P on an album of the list adds its tracks, counting them.
func TestAddToPlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.files.tracks = designtest.DetailTracks()
	r.playlist(t, "Late Night")
	r.playlist(t, "Road Trip 2026")

	drain(t, r.m, clickAlbums(t, r.m.view.albums, albumsview.RowZone{Index: 1}))
	r.key(t, "P")
	require.True(t, r.m.view.addTo.open)
	assert.Equal(t, []string{"Late Night", "Road Trip 2026"}, r.m.view.addTo.names)
	assert.Contains(t, plainFrame(r.m), "╭─ "+addToTitle+" ─")

	r.key(t, keymap.Down)
	r.key(t, keymap.Enter)
	assert.False(t, r.m.view.addTo.open)
	assert.Contains(t, toastTitles(r.m), toastAddedPrefix+"Road Trip 2026 | Dummy · 11 tracks")
	assert.Len(t, entryTitles(t, r, "Road Trip 2026"), 11)

	r.key(t, keymap.Enter)
	require.NotNil(t, r.m.view.detail)
	r.key(t, keymap.Down)

	r.key(t, "P")
	require.True(t, r.m.view.addTo.open)

	rows := splitFrame(r.m)
	assert.Contains(t, rows[fullTop+15], "   3╭─ "+addToTitle, "the menu hangs under the row under the cursor")
	assert.Contains(t, rows[fullTop+16], "│ Late Night")

	r.key(t, keymap.Enter)
	assert.Contains(t, toastTitles(r.m), toastAddedPrefix+"Late Night | Risingson · Massive Attack")
	assert.Equal(t, []string{"Risingson"}, entryTitles(t, r, "Late Night"))
}

// TestAddToNewPlaylist covers the row that creates a playlist: it opens the New playlist dialog,
// which creates the playlist and adds the track to it, and esc and the menu's key close the menu
// with nothing added.
func TestAddToNewPlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.files.tracks = designtest.DetailTracks()
	r.key(t, keymap.Enter)

	r.key(t, "P")
	require.True(t, r.m.view.addTo.open)
	assert.Empty(t, r.m.view.addTo.names)

	r.key(t, keymap.Esc)
	assert.False(t, r.m.view.addTo.open)

	r.key(t, "P")
	r.key(t, "P")
	assert.False(t, r.m.view.addTo.open, "the menu's key closes it")

	r.key(t, "P")
	r.key(t, "x")
	assert.True(t, r.m.view.addTo.open, "other keys wait for the menu to close")

	r.key(t, keymap.Enter)
	require.IsType(t, &playlistname.Dialog{}, r.m.view.dialog)
	typeText(t, r, "Trip Hop")
	r.key(t, keymap.Enter)

	assert.Equal(t, []string{"Angel"}, entryTitles(t, r, "Trip Hop"))
	assert.Contains(t, toastTitles(r.m), toastAddedPrefix+"Trip Hop | Angel · Massive Attack")
}

// TestAddToRows covers what P adds from each kind of row: the current item in the Now playing
// view, a station, which goes in no playlist and says so, and the rows of Favorites and Recently
// played, a track and an album, while an artist opens no menu.
func TestAddToRows(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	_, err := stations.Add(t.Context(), r.db, "Groove Salad", "https://groove.example/stream")
	require.NoError(t, err)

	r.m.view.tab = tabRadio
	r.key(t, keymap.Refresh)
	r.key(t, "P")
	assert.False(t, r.m.view.addTo.open)
	assert.Contains(t, toastTitles(r.m), toastNoStationTitle+" | "+toastNoStationBody)

	angel := localTrack("Angel").Item()
	drain(t, r.m, send(r.m, stateMsg(playback.State{
		Queue: []playback.Entry{{Item: angel, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))

	r.key(t, "o")
	r.key(t, "P")
	require.True(t, r.m.view.addTo.open, "the Now playing view adds what plays")
	r.key(t, keymap.Esc)
	r.key(t, "o")

	request, ok := r.m.addRequest(&actionRow{
		kind: favorites.KindTrack, play: &history.Play{Source: sources.LocalKey, Ref: angel.Ref, Title: "Angel"},
	})
	require.True(t, ok)
	assert.Equal(t, "Angel", request.body(1))

	fav := favorites.FromAlbum(&r.files.listing[0])
	request, ok = r.m.addRequest(&actionRow{kind: favorites.KindAlbum, favorite: &fav})
	require.True(t, ok)
	assert.True(t, request.album)

	track := favoriteTrackOf(t, &angel)
	request, ok = r.m.addRequest(&actionRow{kind: favorites.KindTrack, favorite: &track})
	require.True(t, ok)
	assert.False(t, request.album)

	_, ok = r.m.addRequest(&actionRow{kind: favorites.KindArtist})
	assert.False(t, ok, "an artist adds nothing")

	_, ok = r.m.albumRequest("navidrome:404", "al", "Gone")
	assert.False(t, ok, "an album of a source the TUI does not list adds nothing")
}

// favoriteTrackOf returns the favorite of an item as a track.
func favoriteTrackOf(t *testing.T, item *playback.Item) favorites.Favorite {
	t.Helper()

	fav, err := favorites.FromItem(item, favorites.KindTrack)
	require.NoError(t, err)

	return fav
}

// TestAddToFails covers the failures of the menu: the playlists that do not list, and an add that
// does not go through, each of which a toast reports, and a model whose gofi keeps no playlists,
// which opens no menu.
func TestAddToFails(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	settled(t, r.m, func() tea.Msg { return playlistNamesMsg{err: errors.New("boom"), names: nil} })
	assert.Contains(t, toastTitles(r.m), toastAddFailedTitle+" | "+toast.LogBody)

	failing := addRequest{
		load:  func(context.Context) ([]playback.Item, error) { return nil, errors.New("gone") },
		title: "Mezzanine", artist: "", album: true,
	}
	settled(t, r.m, r.m.addTo("Late Night", failing))

	settled(t, r.m, r.m.addTo("Nowhere", itemRequest(localTrack("Angel").Item())))
	assert.Contains(t, toastTitles(r.m), toastAddFailedTitle+" | "+toast.LogBody)

	_, err := r.own.Find(t.Context(), "Nowhere")
	require.ErrorIs(t, err, playlists.ErrNoPlaylist)

	m, _ := newTestModel(t, "dark")
	assert.Nil(t, m.openAddTo())
	assert.Nil(t, m.addTo("Late Night", failing))

	r.m.view.menu.open = true
	settled(t, r.m, func() tea.Msg { return playlistNamesMsg{err: nil, names: []string{"A"}} })
	assert.False(t, r.m.view.addTo.open, "the menu opens over no other menu")
}
