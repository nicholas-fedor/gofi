// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
)

// TestActionRow covers the row each view's cursor is on, which the favorite and add to playlist
// keys act on: an album of the Albums tab, a track of its detail, the Artists view's column in
// focus, a station of the Radio view, the current item while the Now playing view shows, and none
// on the views and covers that have no such row.
func TestActionRow(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.files.tracks = designtest.DetailTracks()

	row, ok := r.m.actionRow()
	require.True(t, ok)
	assert.Equal(t, favorites.KindAlbum, row.kind)
	assert.Equal(t, r.files.listing[0].Title, row.album.Title)

	r.key(t, keymap.Enter)

	row, ok = r.m.actionRow()
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.kind)
	assert.Equal(t, "Angel", row.track.Title)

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
	assert.Equal(t, favorites.KindStation, row.kind)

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
	assert.Equal(t, favorites.KindStation, row.kind)
	assert.Equal(t, sources.RadioKey, row.item.Source)
}

// TestDetailActionRow covers the rows of Favorites and Recently played: a favorite of any kind,
// and a play, a station's of the station kind.
func TestDetailActionRow(t *testing.T) {
	t.Parallel()

	favs := boardFavoritesDetail(t)
	favs.list.Pos.Cursor = 3

	row, ok := detailCursorRow(favs)
	require.True(t, ok)
	assert.Equal(t, favorites.KindStation, row.kind)
	require.NotNil(t, row.favorite)

	recent := boardRecentDetail(t)
	recent.list.Pos.Cursor = 2

	row, ok = detailCursorRow(recent)
	require.True(t, ok)
	assert.Equal(t, favorites.KindStation, row.kind)
	require.NotNil(t, row.play)

	recent.list.Pos.Cursor = 0
	row, _ = detailCursorRow(recent)
	assert.Equal(t, favorites.KindTrack, row.kind)

	_, ok = listsRow(&playlistsState{})
	assert.False(t, ok, "the list of playlists has no row the keys act on")
}
