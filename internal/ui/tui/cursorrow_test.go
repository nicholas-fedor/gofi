// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"sync"
	"testing"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
)

// TestActionRow covers the row each view's cursor is on, which the favorite and add to playlist
// keys act on:
//   - an album of the Albums tab.
//   - a track of its detail.
//   - the Artists view's column in focus.
//   - a station of the Radio view.
//   - the current item while the Now playing view shows.
//   - none on the views and covers that have no such row.
func TestActionRow(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.files.tracks = designtest.DetailTracks()

	row, ok := r.m.actionRow()
	require.True(t, ok)
	assert.Equal(t, favorites.KindAlbum, row.Kind)
	assert.Equal(t, r.files.listing[0].Title, row.Album.Title)

	r.key(t, keymap.Enter)

	row, ok = r.m.actionRow()
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	assert.Equal(t, "Angel", row.Track.Title)

	r.m.view.detail = loadedAlbumDetail(t, &r.files.listing[0], nil, panelHeight(36))
	_, ok = r.m.actionRow()
	assert.False(t, ok, "a detail with no track is on no row")

	for _, view := range []tab{tabQueue, tabSources, tabPlaylists, tabRadio} {
		r.m.view.tab = view
		_, ok = r.m.actionRow()
		assert.False(t, ok, "%v has no row under its cursor here", view)
	}

	fip := &fakeRadioLister{stations: []radio.Station{{Name: "FIP", ID: 3}}, mu: sync.Mutex{}}
	r.m.view.radio = newRadioView(r.m, fip.list)
	drain(t, r.m, r.m.view.radio.Load())
	row, ok = r.m.actionRow()
	require.True(t, ok)
	assert.Equal(t, favorites.KindStation, row.Kind)

	r.m.openSearch()
	_, ok = r.m.actionRow()
	assert.False(t, ok, "the Search view acts on no row")

	r.m.view.search.Hide()
	r.m.view.nowPlaying.Open = true

	_, ok = r.m.actionRow()
	assert.False(t, ok, "nothing plays")

	stream := stations.Item("FIP", "https://fip.example", "", 0)
	r.m.state = playback.State{Queue: []playback.Entry{{Item: stream, ID: 1}}, Current: 1}

	row, ok = r.m.actionRow()
	require.True(t, ok)
	assert.Equal(t, favorites.KindStation, row.Kind)
	assert.Equal(t, source.RadioKey, row.Item.Source)
}

// TestListsActionRow covers the rows of Favorites and Recently played:
//   - a favorite of any kind.
//   - a play, where a station's play is of the station kind.
//   - the list of playlists, which has no row the keys act on.
func TestListsActionRow(t *testing.T) {
	t.Parallel()

	// moveTo moves the cursor of a detail from the top to a row.
	moveTo := func(lists *playlistsview.State, from, to int) {
		key := keymap.Down
		if to < from {
			key = keymap.Up
		}

		for range max(to-from, from-to) {
			lists.Key(key)
		}
	}

	favs := boardFavoritesLists(t)
	moveTo(favs, 6, 3)

	row, ok := listsRow(favs)
	require.True(t, ok)
	assert.Equal(t, favorites.KindStation, row.Kind)
	require.NotNil(t, row.Favorite)

	recent := boardRecentLists(t)
	moveTo(recent, 5, 2)

	row, ok = listsRow(recent)
	require.True(t, ok)
	assert.Equal(t, favorites.KindStation, row.Kind)
	require.NotNil(t, row.Play)

	moveTo(recent, 2, 0)
	row, _ = listsRow(recent)
	assert.Equal(t, favorites.KindTrack, row.Kind)

	_, ok = listsRow(ownBoardLists(t, layout.FullMinWidth, 36, 0))
	assert.False(t, ok, "the list of playlists has no row the keys act on")
}

// TestSearchPlaylistRow covers a playlist found by a search, on which neither the favorite key
// nor the add to playlist key does anything.
func TestSearchPlaylistRow(t *testing.T) {
	t.Parallel()

	found := media.Results{Playlists: []media.Playlist{{Source: boardYouTubeKey, Ref: "PL1", Title: "Bristol"}}}
	members := []search.Participant{{Searcher: nil, Key: boardYouTubeKey, Name: youtubekind.Name, InSearch: true}}

	s := boardSearch(t, &searchBoard{
		members: members, query: "bristol", rows: 0,
		asker: designtest.SearchAsker{Answers: map[string]search.Answer{boardYouTubeKey: {Results: found}}},
	})
	s.Key(keymap.Down, "")

	_, ok := searchRow(s)
	assert.False(t, ok)
}
