// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stretchr/testify/mock"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// Copy of the favorites' toasts, as the favorites toasts legend words them.
const (
	// toastFavoredTitle reports a favorite marked.
	toastFavoredTitle = "Added to favorites"
	// toastUnfavoredTitle reports a favorite unmarked.
	toastUnfavoredTitle = "Removed from favorites"
	// toastFavoriteFailedTitle reports a favorite that could not change.
	toastFavoriteFailedTitle = "Could not change favorites"
)

// TestLoadMarks covers the marks following what the views hold. The Albums tab's favorite album and
// the current item, a favorite, are marked once the favorites answer, in the list and after the
// player's title. A change to the favorites made by a command marks them again.
func TestLoadMarks(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	album := r.files.listing[1]
	r.favor(t, favorites.FromAlbum(&album))

	angel := localTrack("Angel")
	item := queue.ItemOf(angel)
	fav, err := favorites.FromItem(&item, favorites.KindTrack)
	require.NoError(t, err)
	r.favor(t, fav)

	drain(t, r.m, send(r.m, live.StateMsg(playback.State{
		Queue: []queue.Entry{{Item: item, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))

	assert.True(t, r.m.view.marks.Is(favorites.AlbumKey(&album)))
	assert.True(t, r.m.view.marks.PlayingIs(&item))

	rows := splitFrame(r.m)
	assert.Contains(t, rows[fullTop+4], "* "+album.Title)
	assert.Contains(t, plainFrame(r.m), "Angel *")

	_, err = r.favs.Remove(t.Context(), favorites.AlbumKey(&album))
	require.NoError(t, err)
	drain(t, r.m, send(r.m, ask.ChangedMsg{Kind: changes.KindFavorites}))

	assert.False(t, r.m.view.marks.Is(favorites.AlbumKey(&album)), "a change by a command marks the rows again")
	assert.NotContains(t, splitFrame(r.m)[fullTop+4], "* "+album.Title)
}

// TestLoadMarksWithout covers a model whose gofi keeps no favorites, which asks nothing. It also
// covers the current item of a source the favorites keep nothing of, such as a stream of no
// station, which is no favorite.
func TestLoadMarksWithout(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")
	assert.Nil(t, m.loadMarks())

	r := newListsRig(t)
	stream := stations.Item("Dead Air", "https://dead.example/air", "MP3", 128)

	drain(t, r.m, send(r.m, live.StateMsg(playback.State{
		Queue: []queue.Entry{{Item: stream, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))
	assert.False(t, r.m.view.marks.PlayingIs(&stream))
	assert.Nil(t, r.m.view.marks.AskPlaying(r.favs, &r.m.state, r.m.run), "the item is asked about once")
}

// TestWantedMarks covers the keys the views ask about, among them the Albums tab's albums and the
// album detail's album.
func TestWantedMarks(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	pressAndLoad(t, r.m, keyCode(tea.KeyEnter))

	wanted := r.m.view.marked()
	assert.Contains(t, wanted, favorites.AlbumKey(&r.files.listing[0]))
	assert.Contains(t, wanted, favorites.AlbumKey(&r.files.listing[0]), "the open album's own key")
}

// TestPlaylistDetailMarkKeys covers the keys the marks ask about for the Playlists view: the
// tracks of its detail while it shows, and none of its videos before it opens.
func TestPlaylistDetailMarkKeys(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, _ := playlistsModel(t, lister)
	pressAndLoad(t, m, tabPress(panelview.TabPlaylists))

	video := favorites.TrackKey(lister.videos[0].Source, lister.videos[0].Ref)
	assert.NotContains(t, m.view.marked(), video)

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	assert.Contains(t, m.view.marked(), video)
}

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
	r.files.tracks = library.DetailTracks()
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

	page, err := r.favs.List(t.Context(), favorites.AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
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
	drain(t, r.m, send(r.m, live.StateMsg(playback.State{
		Queue: []queue.Entry{{Item: item, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))

	r.key(t, "o")
	require.True(t, r.m.view.nowPlaying.Showing())
	r.key(t, "*")

	assert.Contains(t, toastTitles(r.m), toastFavoredTitle+" | Groove Salad")
	assert.True(t, r.m.view.marks.PlayingIs(&item))

	r.key(t, "o")
	r.key(t, panelview.TabRadio.Key())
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
	assert.Contains(t, toastTitles(r.m), toastFavoriteFailedTitle+" | "+ask.LogBody)

	m, _ := newTestModel(t, "dark")
	assert.Nil(t, m.toggleFavorite(), "gofi keeps no favorites")
}

// favoritesRig returns a rig whose favorites are, newest first, an artist, an album, a station
// and a track, with Favorites' detail open from the Playlists view.
func favoritesRig(t *testing.T) (*listsRig, stations.Station) {
	t.Helper()

	r := newListsRig(t)

	station, err := stations.NewLibrary(r.db).AddStation(t.Context(), "Groove Salad", "https://groove.example/stream", stations.Details{})
	require.NoError(t, err)

	item := queue.ItemOf(localTrack("Angel"))
	track, err := favorites.FromItem(&item, favorites.KindTrack)
	require.NoError(t, err)

	for _, fav := range []favorites.Favorite{
		track, favorites.FromStation(&station), favorites.FromAlbum(&r.files.listing[1]),
		favorites.FromArtist(&catalog.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air", Albums: 1}),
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

	r.ctrl.EXPECT().Play(mock.Anything, []queue.Item{stations.Item(station.Name, station.URL, "", 0)}, 0).
		Return(nil).Once()

	r.key(t, keymap.Down)
	r.key(t, keymap.Down)
	r.key(t, keymap.Enter)

	r.key(t, keymap.Up)
	r.key(t, keymap.Enter)
	assert.Equal(t, panelview.TabAlbums, r.m.view.tab)
	require.True(t, detailShows(&r.m.view))
	assert.Equal(t, r.files.listing[1].Title, openedTitle(&r.m.view))

	r, _ = favoritesRig(t)
	r.key(t, keymap.Enter)
	assert.Equal(t, panelview.TabAlbums, r.m.view.tab)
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
	assert.Nil(t, m.favorites().Remove(favorites.Favorite{}), "gofi keeps no favorites")
}

// TestRecentDetailKeys covers Recently played. Its plays list newest first, a station's by its
// name. enter on a station's play plays the station again.
func TestRecentDetailKeys(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	station, err := stations.NewLibrary(r.db).AddStation(t.Context(), "NTS Radio 1", "https://nts.example/1", stations.Details{})
	require.NoError(t, err)

	r.played(t, new(queue.ItemOf(localTrack("Angel"))), time.Hour)
	r.played(t, new(stations.Item(station.Name, station.URL, "", 0)), time.Minute)

	r.openOwnLists(t)
	r.key(t, keymap.Down)
	r.key(t, keymap.Enter)

	require.True(t, r.m.view.lists.Detailed())
	require.Len(t, slices.Collect(r.m.view.lists.Tracks()), 2)
	assert.Contains(t, plainFrame(r.m), "2 plays")
	assert.Contains(t, plainFrame(r.m), "Internet radio")

	r.ctrl.EXPECT().Play(mock.Anything, []queue.Item{stations.Item(station.Name, station.URL, "", 0)}, 0).
		Return(nil).Once()
	r.key(t, keymap.Enter)

	drain(t, r.m, send(r.m, ask.ChangedMsg{Kind: changes.KindHistory}))
	assert.Len(t, slices.Collect(r.m.view.lists.Tracks()), 2, "a play that counted lists the plays again")
}
