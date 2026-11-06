// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/marks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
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
	item := playback.ItemOf(angel)
	fav, err := favorites.FromItem(&item, favorites.KindTrack)
	require.NoError(t, err)
	r.favor(t, fav)

	drain(t, r.m, send(r.m, stateMsg(playback.State{
		Queue: []playback.Entry{{Item: item, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))

	assert.True(t, r.m.view.marks.Is(favorites.AlbumKey(&album)))
	assert.True(t, r.m.view.marks.PlayingIs(&item))

	rows := splitFrame(r.m)
	assert.Contains(t, rows[fullTop+4], "* "+album.Title)
	assert.Contains(t, plainFrame(r.m), "Angel *")

	_, err = r.favs.Remove(t.Context(), favorites.AlbumKey(&album))
	require.NoError(t, err)
	drain(t, r.m, send(r.m, favoritesChangedMsg{}))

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

	drain(t, r.m, send(r.m, stateMsg(playback.State{
		Queue: []playback.Entry{{Item: stream, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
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

	wanted := r.m.wantedMarks()
	assert.Contains(t, wanted, favorites.AlbumKey(&r.files.listing[0]))
	opened := openedAlbum(&r.m.view)
	assert.Contains(t, wanted, favorites.AlbumKey(&opened))
}

// TestPlaylistDetailMarkKeys covers the keys the marks ask about for the Playlists view: the
// tracks of its detail while it shows, and none of its videos before it opens.
func TestPlaylistDetailMarkKeys(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, _ := playlistsModel(t, lister)
	pressAndLoad(t, m, tabPress(tabPlaylists))

	video := favorites.TrackKey(lister.videos[0].Source, lister.videos[0].Ref)
	assert.NotContains(t, m.wantedMarks(), video)

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	assert.Contains(t, m.wantedMarks(), video)
}

// TestQueueKeys covers the keys the Queue view asks about while it shows. It asks about its tracks,
// and about its streams apart, whose stations the marks find. It asks nothing while another view
// shows.
func TestQueueKeys(t *testing.T) {
	t.Parallel()

	angel := playback.ItemOf(localTrack("Angel"))
	st := playback.State{Queue: []playback.Entry{
		{Item: angel, ID: 1}, {Item: stations.Item("Groove Salad", "https://groove.example/stream", "", 0), ID: 2},
	}}

	vw := view{tabs: tabSpecs(), tab: tabAlbums}
	assert.Empty(t, queueKeys(nil, &vw, &st))

	vw.tab = tabQueue
	assert.Equal(t, []favorites.Key{favorites.TrackKey(angel.Source, angel.Ref)}, queueKeys(nil, &vw, &st))

	assert.Equal(t, []string{"https://groove.example/stream"}, queuedStreams(&vw, &st))

	vw.tab = tabAlbums
	assert.Empty(t, queuedStreams(&vw, &st))
}

// TestSearchKeys covers the keys the Search view asks about while it shows: its albums and
// tracks, and none while it is closed.
func TestSearchKeys(t *testing.T) {
	t.Parallel()

	found := designtest.SearchResults()
	vw := view{tabs: tabSpecs(), search: boardSearch(t, &searchBoard{
		members: designtest.IdleSearchMembers(t), query: "boards", rows: 0,
		asker: designtest.SearchAsker{
			Answers: map[string]search.Answer{source.LocalKey: {Results: found}},
			Pending: []string{jellyfinKey, navidromeKey},
		},
	})}

	vw.search.Hide()
	assert.Empty(t, vw.searchKeys(nil))

	vw.search.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0 + style.BorderCells})
	vw.search.Resume()
	keys := vw.searchKeys(nil)

	assert.Len(t, keys, len(found.Albums)+len(found.Tracks))
	assert.Contains(t, keys, favorites.AlbumKey(&found.Albums[0]))
	assert.Contains(t, keys, favorites.TrackKey(found.Tracks[0].Source, found.Tracks[0].Ref))
	assert.NotContains(t, keys, favorites.Key{Source: source.LocalKey, Ref: found.Artists[0].Ref, Kind: favorites.KindArtist})
}

// TestArtistsFavoriteKeys covers the keys the Artists view asks the favorites about: its artists,
// the picked artist's albums and the picked album's tracks. It also covers the marks reading each
// kind's key.
func TestArtistsFavoriteKeys(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	keys := artistsFavoriteKeys(nil, s)

	listed := slices.Collect(s.Artists())
	albums := slices.Collect(s.Albums())
	tracks := slices.Collect(s.Tracks())
	require.Len(t, keys, len(listed)+len(albums)+len(tracks))

	favs := marks.New()
	favs.Set(favorites.ArtistKey(&listed[0]), true)
	favs.Set(favorites.AlbumKey(&albums[1]), true)
	favs.Set(favorites.TrackKey(tracks[2].Source, tracks[2].Ref), true)

	assert.True(t, favs.Artist(&listed[0]))
	assert.False(t, favs.Artist(&listed[1]))
	assert.True(t, favs.Album(&albums[1]))
	assert.False(t, favs.Album(&albums[0]))
	assert.True(t, favs.Track(&tracks[2]))
	assert.False(t, favs.Track(&tracks[0]))
}
