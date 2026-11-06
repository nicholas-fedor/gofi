// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// toastTitles returns the titles of the toasts that show.
func toastTitles(m *Model) []string {
	titles := make([]string, 0, len(m.view.toasts.Shown()))
	for _, each := range m.view.toasts.Shown() {
		titles = append(titles, each.Title+" | "+each.Body)
	}

	return titles
}

// TestToggleFavorite covers the favorite key on the row under the cursor, first on an album of the
// Albums tab and then on a track of its detail. A press marks the row and says so, and a second
// press unmarks it. Each press is followed at once by its mark.
func TestToggleFavorite(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.files.tracks = designtest.DetailTracks()
	album := r.files.listing[2]
	drain(t, r.m, clickAlbums(t, r.m.view.albums, albumsview.RowZone{Index: 2}))

	r.key(t, "*")

	found, err := r.favs.Is(t.Context(), []favorites.Key{favorites.AlbumKey(&album)})
	require.NoError(t, err)
	assert.True(t, found[favorites.AlbumKey(&album)])
	assert.Contains(t, toastTitles(r.m), toastFavoredTitle+" | "+album.Title+" · "+album.Artist)
	assert.Contains(t, splitFrame(r.m)[fullTop+5], "* "+album.Title)

	r.key(t, keymap.Enter)
	require.True(t, detailShows(&r.m.view))
	assert.Contains(t, splitFrame(r.m)[fullTop+2], album.Title+" *", "the detail marks a favorite album")

	r.key(t, "*")

	angel := r.files.tracks[0]
	assert.True(t, r.m.view.marks.Track(&angel))
	assert.Contains(t, toastTitles(r.m), toastFavoredTitle+" | Angel · Massive Attack")

	r.key(t, "*")

	assert.False(t, r.m.view.marks.Track(&angel))
	assert.Contains(t, toastTitles(r.m), toastUnfavoredTitle+" | Angel · Massive Attack")

	page, err := r.favs.List(t.Context(), favorites.AnyKind, media.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Len(t, page.Items, 1, "the album stays, the track goes")
}

// TestToggleFavoritePlaying covers the favorite key in the Now playing view, which marks what
// plays, a radio stream as its station. It also covers the Radio view, whose favorite stations list
// first.
func TestToggleFavoritePlaying(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	_, err := stations.NewLibrary(r.db).AddStation(t.Context(), "dublab", "https://dublab.example/stream", stations.Details{})
	require.NoError(t, err)

	groove, err := stations.NewLibrary(r.db).AddStation(t.Context(), "Groove Salad", "https://groove.example/stream", stations.Details{})
	require.NoError(t, err)

	item := stations.Item(groove.Name, groove.URL, "MP3", 128)
	drain(t, r.m, send(r.m, stateMsg(playback.State{
		Queue: []playback.Entry{{Item: item, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))

	r.key(t, "o")
	require.True(t, r.m.view.nowPlaying.Showing())
	r.key(t, "*")

	assert.Contains(t, toastTitles(r.m), toastFavoredTitle+" | Groove Salad")
	assert.True(t, r.m.view.marks.PlayingIs(&item))

	r.key(t, "o")
	r.key(t, tabRadio.key())
	listed := r.m.view.radio.Stations()
	require.Len(t, listed, 2)
	assert.Equal(t, "Groove Salad", listed[0].Name, "a favorite station lists first")
	assert.True(t, listed[0].Favorite)

	_, moved := r.m.view.radio.Key(keymap.Down, "")
	require.True(t, moved)
	r.key(t, "*")

	listed = r.m.view.radio.Stations()
	assert.True(t, listed[0].Favorite && listed[1].Favorite)

	focused, ok := r.m.view.radio.Focused()
	require.True(t, ok)
	require.NotNil(t, focused.Station)
	assert.Equal(t, "dublab", focused.Station.Name, "the cursor keeps its station")
}

// TestToggleFavoriteFails covers a favorite that cannot change, which the error toast reports, and
// a model with no row under the cursor, which does nothing.
func TestToggleFavoriteFails(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	require.NoError(t, r.db.Close())

	r.key(t, "*")
	assert.Contains(t, toastTitles(r.m), toastFavoriteFailedTitle+" | "+toast.LogBody)

	m, _ := newTestModel(t, "dark")
	assert.Nil(t, m.toggleFavorite(), "gofi keeps no favorites")
}

// TestFavoriteOf covers the favorite each kind of row is: a play of a track, a play of a station
// by its ID, a station gone since, a listed station, artist and track, and a row of no kind.
func TestFavoriteOf(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	ctx := t.Context()

	station, err := stations.NewLibrary(r.db).AddStation(ctx, "NTS Radio 1", "https://nts.example/1", stations.Details{})
	require.NoError(t, err)

	track := library.PlayItem(&history.Play{Source: source.LocalKey, Ref: "/music/a.flac", Title: "A", Started: time.Now()})

	row := tuiview.RowOf(favorites.KindTrack)
	row.Play = &history.Play{Source: track.Source, Ref: track.Ref, Title: track.Title}

	fav, err := favoriteOf(ctx, r.favs, stations.NewLibrary(r.db), &row)
	require.NoError(t, err)
	assert.Equal(t, favorites.Key{Source: source.LocalKey, Ref: "/music/a.flac", Kind: favorites.KindTrack}, fav.Key())

	row = tuiview.RowOf(favorites.KindStation)
	row.Play = &history.Play{Source: source.RadioKey, Ref: "1", Title: station.Name}

	fav, err = favoriteOf(ctx, r.favs, stations.NewLibrary(r.db), &row)
	require.NoError(t, err)
	assert.Equal(t, favorites.StationKey(station.ID), fav.Key())

	row.Play.Ref = "99"
	_, err = favoriteOf(ctx, r.favs, stations.NewLibrary(r.db), &row)
	require.ErrorIs(t, err, stations.ErrGone)

	listed := tuiview.RowOf(favorites.KindStation)
	listed.Station = &stations.Station{ID: station.ID, Name: station.Name}

	fav, err = listedFavorite(&listed)
	require.NoError(t, err)
	assert.Equal(t, station.Name, fav.Title)

	artist := tuiview.RowOf(favorites.KindArtist)
	artist.Artist = media.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air"}

	fav, err = listedFavorite(&artist)
	require.NoError(t, err)
	assert.Equal(t, favorites.KindArtist, fav.Kind)

	_, err = listedFavorite(new(tuiview.RowOf(favorites.Kind(9))))
	require.ErrorIs(t, err, favorites.ErrBadKind)
}

// favoritesRig returns a rig whose favorites are, newest first, an artist, an album, a station
// and a track, with Favorites' detail open from the Playlists view.
func favoritesRig(t *testing.T) (*listsRig, stations.Station) {
	t.Helper()

	r := newListsRig(t)

	station, err := stations.NewLibrary(r.db).AddStation(t.Context(), "Groove Salad", "https://groove.example/stream", stations.Details{})
	require.NoError(t, err)

	item := playback.ItemOf(localTrack("Angel"))
	track, err := favorites.FromItem(&item, favorites.KindTrack)
	require.NoError(t, err)

	for _, fav := range []favorites.Favorite{
		track, favorites.FromStation(&station), favorites.FromAlbum(&r.files.listing[1]),
		favorites.FromArtist(&media.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air", Albums: 1}),
	} {
		r.favor(t, fav)
	}

	r.openOwnLists(t)
	r.key(t, keymap.Enter)
	require.True(t, r.m.view.lists.Detailed())
	require.Len(t, slices.Collect(r.m.view.lists.Tracks()), 4)

	return r, station
}

// TestFavoritesDetailKeys covers enter on Favorites' rows. A station plays, and an album opens its
// detail on the Albums tab. An artist opens its albums there.
func TestFavoritesDetailKeys(t *testing.T) {
	t.Parallel()

	r, station := favoritesRig(t)
	frame := plainFrame(r.m)
	assert.Contains(t, frame, "1 track  ·  1 album  ·  1 artist  ·  1 station")
	assert.Contains(t, frame, "x remove · esc back")

	r.ctrl.EXPECT().Play(mock.Anything, []playback.Item{stations.Item(station.Name, station.URL, "", 0)}, 0).
		Return(nil).Once()

	r.key(t, keymap.Down)
	r.key(t, keymap.Down)
	r.key(t, keymap.Enter)

	r.key(t, keymap.Up)
	r.key(t, keymap.Enter)
	assert.Equal(t, tabAlbums, r.m.view.tab)
	require.True(t, detailShows(&r.m.view))
	assert.Equal(t, r.files.listing[1].Title, openedAlbum(&r.m.view).Title)

	r, _ = favoritesRig(t)
	r.key(t, keymap.Enter)
	assert.Equal(t, tabAlbums, r.m.view.tab)
	assert.Equal(t, albumsview.Artist{Ref: "Air", Name: "Air"}, r.m.view.albums.Artist())
}

// TestFavoritesRemove covers x on Favorites, which removes the favorite under the cursor at once
// and says so. Favorites then lists again, keeping the cursor in range.
func TestFavoritesRemove(t *testing.T) {
	t.Parallel()

	r, station := favoritesRig(t)

	for range 3 {
		r.key(t, keymap.Down)
	}

	r.key(t, "x")

	assert.Contains(t, toastTitles(r.m), toastUnfavoredTitle+" | Angel · Massive Attack")
	require.True(t, r.m.view.lists.Detailed())
	assert.Len(t, slices.Collect(r.m.view.lists.Tracks()), 3)
	assert.Equal(t, station.Name, focusedTrack(t, r.m).Title, "the cursor stays in range")

	m, _ := newTestModel(t, "dark")
	assert.Nil(t, m.removeFavorite(favorites.Favorite{}), "gofi keeps no favorites")
}

// TestRecentDetailKeys covers Recently played. Its plays list newest first, a station's by its
// name. enter on a station's play plays the station again.
func TestRecentDetailKeys(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	station, err := stations.NewLibrary(r.db).AddStation(t.Context(), "NTS Radio 1", "https://nts.example/1", stations.Details{})
	require.NoError(t, err)

	r.played(t, new(playback.ItemOf(localTrack("Angel"))), time.Hour)
	r.played(t, new(stations.Item(station.Name, station.URL, "", 0)), time.Minute)

	r.openOwnLists(t)
	r.key(t, keymap.Down)
	r.key(t, keymap.Enter)

	require.True(t, r.m.view.lists.Detailed())
	require.Len(t, slices.Collect(r.m.view.lists.Tracks()), 2)
	assert.Contains(t, plainFrame(r.m), "2 plays")
	assert.Contains(t, plainFrame(r.m), "Internet radio")

	r.ctrl.EXPECT().Play(mock.Anything, []playback.Item{stations.Item(station.Name, station.URL, "", 0)}, 0).
		Return(nil).Once()
	r.key(t, keymap.Enter)

	drain(t, r.m, send(r.m, historyChangedMsg{}))
	assert.Len(t, slices.Collect(r.m.view.lists.Tracks()), 2, "a play that counted lists the plays again")

	failed, ok := r.m.playStation("")().(errMsg)
	require.True(t, ok)
	require.ErrorIs(t, failed.err, stations.ErrGone, "a play of no station plays nothing")
}
