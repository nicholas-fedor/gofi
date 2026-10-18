// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// favoritesRig returns a rig whose favorites are, newest first, an artist, an album, a station
// and a track, with Favorites' detail open from the Playlists view.
func favoritesRig(t *testing.T) (*listsRig, stations.Station) {
	t.Helper()

	r := newListsRig(t)

	station, err := stations.Add(t.Context(), r.db, "Groove Salad", "https://groove.example/stream")
	require.NoError(t, err)

	item := localTrack("Angel").Item()
	track, err := favorites.FromItem(&item, favorites.KindTrack)
	require.NoError(t, err)

	for _, fav := range []favorites.Favorite{
		track, favorites.FromStation(&station), favorites.FromAlbum(&r.files.listing[1]),
		favorites.FromArtist(&sources.Artist{Source: sources.LocalKey, Ref: "Air", Name: "Air", Albums: 1}),
	} {
		r.favor(t, fav)
	}

	r.openOwnLists(t)
	r.key(t, keymap.Enter)
	require.NotNil(t, r.m.view.lists.detail)
	require.Len(t, r.m.view.lists.detail.favorites, 4)

	return r, station
}

// TestFavoritesDetailKeys covers enter on Favorites' rows: a station plays, an album opens its
// detail on the Albums tab, and an artist opens its albums there.
func TestFavoritesDetailKeys(t *testing.T) {
	t.Parallel()

	r, station := favoritesRig(t)
	frame := plainFrame(r.m)
	assert.Contains(t, frame, "1 track  ·  1 album  ·  1 artist  ·  1 station")
	assert.Contains(t, frame, favoritesHint)

	r.ctrl.EXPECT().Play(mock.Anything, []playback.Item{stations.Item(station.Name, station.URL, "", 0)}, 0).
		Return(nil).Once()

	r.m.view.lists.detail.list.Pos.Cursor = 2
	r.key(t, keymap.Enter)

	r.m.view.lists.detail.list.Pos.Cursor = 1
	r.key(t, keymap.Enter)
	assert.Equal(t, tabAlbums, r.m.view.tab)
	require.NotNil(t, r.m.view.detail)
	assert.Equal(t, r.files.listing[1].Title, r.m.view.detail.Album().Title)

	r, _ = favoritesRig(t)
	r.key(t, keymap.Enter)
	assert.Equal(t, tabAlbums, r.m.view.tab)
	assert.Equal(t, albumsview.Artist{Ref: "Air", Name: "Air"}, r.m.view.albums.Artist())
}

// TestFavoritesRemove covers x on Favorites, which removes the favorite under the cursor at once
// and says so, and lists Favorites again, keeping the cursor in range.
func TestFavoritesRemove(t *testing.T) {
	t.Parallel()

	r, _ := favoritesRig(t)
	r.m.view.lists.detail.list.Pos.Cursor = 3

	r.key(t, removeKey)

	assert.Contains(t, toastTitles(r.m), toastUnfavoredTitle+" | Angel · Massive Attack")
	require.NotNil(t, r.m.view.lists.detail)
	assert.Len(t, r.m.view.lists.detail.favorites, 3)
	assert.Equal(t, 2, r.m.view.lists.detail.list.Pos.Cursor)

	r.m.view.lists.detail.list.Pos.Cursor = 9
	cmd, ok := r.m.builtinKey(r.m.view.lists.detail, removeKey)
	assert.True(t, ok, "x on no row is still Favorites' key")
	assert.Nil(t, cmd)
}

// TestRecentDetailKeys covers Recently played: its plays newest first, a station's by its name,
// and enter on a station's play, which plays the station again.
func TestRecentDetailKeys(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	station, err := stations.Add(t.Context(), r.db, "NTS Radio 1", "https://nts.example/1")
	require.NoError(t, err)

	r.played(t, new(localTrack("Angel").Item()), time.Hour)
	r.played(t, new(stations.Item(station.Name, station.URL, "", 0)), time.Minute)

	r.openOwnLists(t)
	r.m.view.lists.list.Cursor = 1
	r.key(t, keymap.Enter)

	detail := r.m.view.lists.detail
	require.NotNil(t, detail)
	require.Len(t, detail.plays.plays, 2)
	assert.Contains(t, plainFrame(r.m), "2 plays")
	assert.Contains(t, plainFrame(r.m), "Internet radio")

	r.ctrl.EXPECT().Play(mock.Anything, []playback.Item{stations.Item(station.Name, station.URL, "", 0)}, 0).
		Return(nil).Once()
	r.key(t, keymap.Enter)

	drain(t, r.m, send(r.m, historyChangedMsg{}))
	assert.Len(t, r.m.view.lists.detail.plays.plays, 2, "a play that counted lists the plays again")

	assert.Nil(t, r.m.playStation(new(rowOf(favorites.KindStation))), "a row of no list plays no station")
}
