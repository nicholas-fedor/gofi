// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestActionRow covers the row each view's cursor is on, which the favorite and add to playlist
// keys act on: an album of the Albums tab, a track of its detail, the Artists view's column in
// focus, a station of the Radio view, the current item while the Now playing view shows, and none
// on the views and covers that have no such row.
func TestActionRow(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.files.tracks = detailTracks()

	row, ok := r.m.actionRow()
	require.True(t, ok)
	assert.Equal(t, favorites.KindAlbum, row.kind)
	assert.Equal(t, r.files.listing[0].Title, row.album.Title)

	r.key(t, keymap.Enter)

	row, ok = r.m.actionRow()
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.kind)
	assert.Equal(t, "Angel", row.track.Title)

	r.m.view.shelf.detail.pos.Cursor = len(r.files.tracks)
	_, ok = r.m.actionRow()
	assert.False(t, ok, "a cursor past the tracks is on no row")

	for _, view := range []tab{tabQueue, tabSources, tabPlaylists, tabRadio} {
		r.m.view.tab = view
		_, ok = r.m.actionRow()
		assert.False(t, ok, "%v has no row under its cursor here", view)
	}

	r.m.view.radio.stations = []radioStation{{name: "FIP", id: 3}}
	row, ok = r.m.actionRow()
	require.True(t, ok)
	assert.Equal(t, favorites.KindStation, row.kind)

	r.m.view.searching = true
	_, ok = r.m.actionRow()
	assert.False(t, ok, "the Search view acts on no row")

	r.m.view.searching = false
	r.m.view.nowPlaying.open = true

	_, ok = r.m.actionRow()
	assert.False(t, ok, "nothing plays")

	stream := stationItem("FIP", "https://fip.example", "", 0)
	r.m.state = playback.State{Queue: []playback.Entry{{Item: stream, ID: 1}}, Current: 1}

	row, ok = r.m.actionRow()
	require.True(t, ok)
	assert.Equal(t, favorites.KindStation, row.kind)
	assert.Equal(t, sources.RadioKey, row.item.Source)
}

// TestArtistsActionRow covers the Artists view's row under the cursor of its column in focus: an
// album, then an artist, then a track, and none past a column's end.
func TestArtistsActionRow(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	row, ok := s.actionRow()
	require.True(t, ok)
	assert.Equal(t, "Mezzanine", row.album.Title)

	s.focus = artistsPaneArtists
	row, ok = s.actionRow()
	require.True(t, ok)
	assert.Equal(t, "Massive Attack", row.artist.Name)

	s.focus = artistsPaneTracks
	row, ok = s.actionRow()
	require.True(t, ok)
	assert.Equal(t, "Angel", row.track.Title)

	s.trackList.Cursor = len(s.tracks)
	_, ok = s.actionRow()
	assert.False(t, ok)

	s.focus = artistsPane(9)
	_, ok = s.actionRow()
	assert.False(t, ok)
}

// TestDetailActionRow covers the rows of Favorites and Recently played: a favorite of any kind,
// and a play, a station's of the station kind.
func TestDetailActionRow(t *testing.T) {
	t.Parallel()

	favs := boardFavoritesDetail(t)
	favs.pos.Cursor = 3

	row, ok := detailCursorRow(favs)
	require.True(t, ok)
	assert.Equal(t, favorites.KindStation, row.kind)
	require.NotNil(t, row.favorite)

	recent := boardRecentDetail(t)
	recent.pos.Cursor = 2

	row, ok = detailCursorRow(recent)
	require.True(t, ok)
	assert.Equal(t, favorites.KindStation, row.kind)
	require.NotNil(t, row.play)

	recent.pos.Cursor = 0
	row, _ = detailCursorRow(recent)
	assert.Equal(t, favorites.KindTrack, row.kind)

	_, ok = listsRow(&playlistsState{})
	assert.False(t, ok, "the list of playlists has no row the keys act on")
}
