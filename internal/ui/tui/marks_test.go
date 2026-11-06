// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/live"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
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

	drain(t, r.m, send(r.m, live.StateMsg(playback.State{
		Queue: []playback.Entry{{Item: item, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))

	assert.True(t, r.m.view.marks.Is(favorites.AlbumKey(&album)))
	assert.True(t, r.m.view.marks.PlayingIs(&item))

	rows := splitFrame(r.m)
	assert.Contains(t, rows[fullTop+4], "* "+album.Title)
	assert.Contains(t, plainFrame(r.m), "Angel *")

	_, err = r.favs.Remove(t.Context(), favorites.AlbumKey(&album))
	require.NoError(t, err)
	drain(t, r.m, send(r.m, tuiview.ChangedMsg{Kind: changes.KindFavorites}))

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

	wanted := r.m.view.marked()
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
	assert.NotContains(t, m.view.marked(), video)

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	assert.Contains(t, m.view.marked(), video)
}
