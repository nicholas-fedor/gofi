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
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/playlistname"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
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

// TestAddToPlaylist covers P on the track under an album detail's cursor. The menu opens under the
// row on gofi's own playlists and the row that creates one. enter adds the track to the playlist
// under the cursor and says so. P on an album of the list adds its tracks, counting them.
func TestAddToPlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.files.tracks = library.DetailTracks()
	r.playlist(t, "Late Night")
	r.playlist(t, "Road Trip 2026")

	drain(t, r.m, clickAlbums(t, r.m.view.albums, albumsview.RowZone{Index: 1}))
	r.key(t, "P")
	require.True(t, r.m.view.addTo.Showing())
	assert.Contains(t, plainFrame(r.m), "╭─ Add to playlist ─")
	assert.Contains(t, plainFrame(r.m), "│ Late Night")
	assert.Contains(t, plainFrame(r.m), "│ Road Trip 2026")

	r.key(t, keymap.Down)
	r.key(t, keymap.Enter)
	assert.False(t, r.m.view.addTo.Showing())
	assert.Contains(t, toastTitles(r.m), toastAddedPrefix+"Road Trip 2026 | Dummy · 11 tracks")
	assert.Len(t, entryTitles(t, r, "Road Trip 2026"), 11)

	r.key(t, keymap.Enter)
	require.True(t, detailShows(&r.m.view))
	r.key(t, keymap.Down)

	r.key(t, "P")
	require.True(t, r.m.view.addTo.Showing())

	rows := splitFrame(r.m)
	assert.Contains(t, rows[fullTop+15], "   3╭─ Add to playlist", "the menu hangs under the row under the cursor")
	assert.Contains(t, rows[fullTop+16], "│ Late Night")

	r.key(t, keymap.Enter)
	assert.Contains(t, toastTitles(r.m), toastAddedPrefix+"Late Night | Risingson · Massive Attack")
	assert.Equal(t, []string{"Risingson"}, entryTitles(t, r, "Late Night"))
}

// TestAddToNewPlaylist covers the row that creates a playlist. It opens the New playlist dialog,
// which creates the playlist and adds the track to it. esc and the menu's key close the menu with
// nothing added.
func TestAddToNewPlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.files.tracks = library.DetailTracks()
	r.key(t, keymap.Enter)

	r.key(t, "P")
	require.True(t, r.m.view.addTo.Showing())
	assert.Equal(t, 0, r.m.view.addTo.Cursor(), "the cursor is on the row that creates a playlist")

	r.key(t, keymap.Esc)
	assert.False(t, r.m.view.addTo.Showing())

	r.key(t, "P")
	r.key(t, "P")
	assert.False(t, r.m.view.addTo.Showing(), "the menu's key closes it")

	r.key(t, "P")
	r.key(t, "x")
	assert.True(t, r.m.view.addTo.Showing(), "other keys wait for the menu to close")

	r.key(t, keymap.Enter)
	require.IsType(t, &playlistname.Dialog{}, r.m.view.dialog)
	typeText(t, r, "Trip Hop")
	r.key(t, keymap.Enter)

	assert.Equal(t, []string{"Angel"}, entryTitles(t, r, "Trip Hop"))
	assert.Contains(t, toastTitles(r.m), toastAddedPrefix+"Trip Hop | Angel · Massive Attack")
}

// TestAddToRows covers what P adds from each kind of row:
//   - the current item in the Now playing view.
//   - a station, which goes in no playlist and says so.
//   - the rows of Favorites and Recently played, a track and an album.
//   - an artist, which opens no menu.
func TestAddToRows(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	_, err := stations.NewLibrary(r.db).AddStation(t.Context(), "Groove Salad", "https://groove.example/stream", stations.Details{})
	require.NoError(t, err)

	r.m.view.tab = panelview.TabRadio
	r.key(t, keymap.Refresh)
	r.key(t, "P")
	assert.False(t, r.m.view.addTo.Showing())
	assert.Contains(t, toastTitles(r.m), toastNoStationTitle+" | "+toastNoStationBody)

	angel := queue.ItemOf(localTrack("Angel"))
	drain(t, r.m, send(r.m, live.StateMsg(playback.State{
		Queue: []queue.Entry{{Item: angel, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))

	r.key(t, "o")
	r.key(t, "P")
	require.True(t, r.m.view.addTo.Showing(), "the Now playing view adds what plays")
	r.key(t, keymap.Esc)
	r.key(t, "o")

	request, ok := r.m.addRequest(&panelview.Row{
		Kind: favorites.KindTrack, Play: &history.Play{Source: source.LocalKey, Ref: angel.Ref, Title: "Angel"},
	})
	require.True(t, ok)
	assert.Equal(t, "Angel", request.Title)
	assert.Empty(t, request.Artist)

	fav := favorites.FromAlbum(&r.files.listing[0])
	request, ok = r.m.addRequest(&panelview.Row{Kind: favorites.KindAlbum, Favorite: &fav})
	require.True(t, ok)
	assert.True(t, request.Album)

	track := favoriteTrackOf(t, &angel)
	request, ok = r.m.addRequest(&panelview.Row{Kind: favorites.KindTrack, Favorite: &track})
	require.True(t, ok)
	assert.False(t, request.Album)

	_, ok = r.m.addRequest(&panelview.Row{Kind: favorites.KindArtist})
	assert.False(t, ok, "an artist adds nothing")

	_, ok = r.m.albumRequest("subsonic:404", "al", "Gone")
	assert.False(t, ok, "an album of a source the TUI does not list adds nothing")
}

// TestAddToFails covers the failures of the menu. The playlists that do not list and an add that
// does not go through each show a toast. A model whose gofi keeps no playlists opens no menu.
func TestAddToFails(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	settled(t, r.m, func() tea.Msg { return playlistsview.ListedMsg{Err: errors.New("boom"), Names: nil} })
	assert.Contains(t, toastTitles(r.m), toastAddFailedTitle+" | "+ask.LogBody)

	failing := playlistsview.AddRequest{
		Load:  func(context.Context) ([]queue.Item, error) { return nil, errors.New("gone") },
		Title: "Mezzanine", Artist: "", Album: true,
	}
	settled(t, r.m, r.m.view.addTo.Add("Late Night", failing))

	settled(t, r.m, r.m.view.addTo.Add("Nowhere", itemRequest(new(queue.ItemOf(localTrack("Angel"))))))
	assert.Contains(t, toastTitles(r.m), toastAddFailedTitle+" | "+ask.LogBody)

	_, err := r.own.Find(t.Context(), "Nowhere")
	require.ErrorIs(t, err, playlists.ErrNoPlaylist)

	m, _ := newTestModel(t, "dark")
	assert.Nil(t, m.openAddTo())
	assert.Nil(t, m.view.addTo.Add("Late Night", failing))

	r.m.view.tab = panelview.TabSources
	r.m.view.sources.OpenMenu()
	settled(t, r.m, func() tea.Msg { return playlistsview.ListedMsg{Err: nil, Names: []string{"A"}} })
	assert.False(t, r.m.view.addTo.Showing(), "the menu opens over no other menu")
}
