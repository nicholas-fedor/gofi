// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// The station the fake stations hold.
const (
	// boardStation is its name.
	boardStation = "Groove Salad"
	// boardStationURL is its stream address.
	boardStationURL = "https://groove.example/stream"
)

// fakeStations holds one station, under one ID.
type fakeStations struct {
	// ref is the ID of the station it holds, or "" for none.
	ref string
}

// Find returns the station the fake holds when ref is its ID.
//
// Parameters:
//   - _: unused.
//   - ref: the station's ID.
//
// Returns:
//   - stations.Station: the station.
//   - error: [stations.ErrGone] for another ID.
func (f *fakeStations) Find(_ context.Context, ref string) (stations.Station, error) {
	if f.ref == "" || ref != f.ref {
		return stations.Station{}, stations.ErrGone
	}

	return stations.Station{Name: boardStation, URL: boardStationURL}, nil
}

// TestDetailKeys covers the playlist detail's keys.
//
// Enter plays the playlist from the cursor's video. a adds the video and A the playlist, each as
// items queued from it. The list keys move the cursor. Other keys are the caller's, esc among them.
func TestDetailKeys(t *testing.T) {
	t.Parallel()

	r := likedRig(t)
	open := r.d
	items := queue.OfList(open.list.Tracks, catalog.Origin{Source: accounts.YouTubeKey, Ref: playliststest.LikedRef})

	mock.InOrder(
		r.ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, items[1:2]).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	cmd, ok := open.Key(keymap.Down)
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, paging.Position{Cursor: 1, Offset: 0, Free: false}, open.list.Pos)

	for _, key := range []string{keymap.Enter, keymap.Add, keymap.AddAlbum} {
		cmd, ok = open.Key(key)
		require.True(t, ok, key)
		require.NotNil(t, cmd, key)
		assert.Nil(t, cmd(), key)
	}

	_, ok = open.Key(keymap.Esc)
	assert.False(t, ok, "esc is the caller's, which closes the detail")

	_, ok = open.Key(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}.String())
	assert.False(t, ok, "the playback keys are the caller's")
}

// TestFavoritesKeys covers the keys of Favorites' rows.
//
// Enter on an album asks to open its detail, and on an artist to open its albums. x asks to unmark
// the favorite under the cursor. Enter on a track is the detail's own, which plays from it.
func TestFavoritesKeys(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 0)
	favs := playliststest.BoardFavorites()

	// tests lists the rows with the key pressed on each and the ask it gives.
	tests := []struct {
		want tea.Msg
		name string
		key  string
		row  int
	}{
		{view.OpenAlbumMsg{Album: favs[1].AsAlbum()}, "an album opens", keymap.Enter, 1},
		{view.OpenArtistMsg{Artist: catalog.Artist{
			Source: designtest.ServerKey, Ref: favs[4].Ref, Name: "Massive Attack", Albums: 0,
		}}, "an artist opens", keymap.Enter, 4},
		{view.UnfavorMsg{Favorites: favs[:1]}, "x unmarks", keymap.Remove, 0},
	}

	for _, tt := range tests {
		r.d.list.Pos.Cursor = tt.row

		cmd, ok := r.d.detailKey(tt.key)
		assert.True(t, ok, tt.name)
		assert.Equal(t, []tea.Msg{tt.want}, settled(t, cmd), tt.name)
	}

	r.d.list.Pos.Cursor = 0

	_, ok := r.d.detailKey(keymap.Enter)
	assert.False(t, ok, "enter on a track is the open's own")

	_, ok = r.d.detailKey(keymap.Edit)
	assert.False(t, ok, "Favorites keeps its name")

	r.ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(nil).Once()

	cmd, ok := r.d.Key(keymap.Enter)
	require.True(t, ok)
	assert.Empty(t, settled(t, cmd))

	r.d.list.Pos.Cursor = len(favs)

	cmd, ok = r.d.detailKey(keymap.Remove)
	assert.True(t, ok, "x on no row is still Favorites' key")
	assert.Empty(t, settled(t, cmd))

	_, ok = r.d.detailKey(keymap.Enter)
	assert.False(t, ok)
}

// TestFavoritesPicked covers the keys on the favorites the user picked: t picks them, x asks to
// unmark them all, and esc drops them before the caller goes back.
func TestFavoritesPicked(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 0)
	favs := playliststest.BoardFavorites()

	for _, key := range []string{keymap.Select, keymap.SelectDown, keymap.SelectDown} {
		_, ok := r.d.Key(key)
		require.True(t, ok, key)
	}

	assert.Len(t, r.d.Picked(), 3)

	cmd, ok := r.d.Key(keymap.Remove)
	require.True(t, ok)
	assert.Equal(t, []tea.Msg{view.UnfavorMsg{Favorites: favs[:3]}}, settled(t, cmd))

	_, ok = r.d.Key(keymap.Esc)
	assert.True(t, ok, "esc drops the favorites picked")
	assert.Nil(t, r.d.Picked())

	_, ok = r.d.Key(keymap.Esc)
	assert.False(t, ok, "then esc is the caller's")
	assert.Nil(t, unfavor([]view.Row{view.RowOf(favorites.KindTrack)}), "a row with no favorite asks nothing")
}

// TestStationKeys covers enter on a station of Favorites and on a station's play of Recently
// played, each of which plays the station the user added.
//
// A station that is gone plays nothing and fails as the runtime's calls report it, and a detail
// that keeps no stations does nothing.
func TestStationKeys(t *testing.T) {
	t.Parallel()

	favs := playliststest.BoardFavorites()
	recent := playliststest.BoardPlays().Plays

	for _, tt := range []struct {
		name      string
		ref       string
		list, row int
	}{
		{"a favorite station", favs[3].Ref, 0, 3},
		{"a station's play", recent[2].Ref, 1, 2},
	} {
		kept := &fakeStations{ref: tt.ref}
		r := stationsRig(t, tt.list, kept)
		r.d.list.Pos.Cursor = tt.row

		r.ctrl.EXPECT().Play(mock.Anything, []queue.Item{stations.Item(boardStation, boardStationURL, "", "", 0)}, 0).
			Return(nil).Once()

		cmd, ok := r.d.detailKey(keymap.Enter)
		assert.True(t, ok, tt.name)
		assert.Empty(t, settled(t, cmd), tt.name)

		kept.ref = ""

		cmd, ok = r.d.detailKey(keymap.Enter)
		assert.True(t, ok, tt.name)

		msgs := settled(t, cmd)
		require.Len(t, msgs, 1, tt.name)
		failed, isCall := msgs[0].(calledMsg)
		require.True(t, isCall, tt.name)
		require.ErrorIs(t, failed.err, stations.ErrGone, tt.name)

		none := builtinRig(t, tt.list)
		none.d.list.Pos.Cursor = tt.row

		cmd, ok = none.d.detailKey(keymap.Enter)
		assert.True(t, ok, tt.name)
		assert.Empty(t, settled(t, cmd), "%s: no stations, no play", tt.name)
	}
}

// TestRecentKeys covers x on a station's play of Recently played, which unmarks nothing there.
func TestRecentKeys(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 1)
	r.d.list.Pos.Cursor = 2

	_, ok := r.d.detailKey(keymap.Remove)
	assert.False(t, ok, "a play is no favorite to unmark")
}

// TestDetailKeyRouting covers the detail keys left to the detail's own: another source's
// playlist edits nothing, and neither does one of gofi's while it keeps no playlists.
func TestDetailKeyRouting(t *testing.T) {
	t.Parallel()

	_, ok := likedRig(t).d.detailKey(keymap.Edit)
	assert.False(t, ok)

	lister := ownLister()
	playlist := playlistRow(&playliststest.OwnPlaylistRows()[playliststest.OwnCursor])
	late := newRig(t, &playlist, &Rows{Builtins: lister, Own: ownLibrary(), Lists: lister}, testDeps(t, nil, nil))

	_, ok = late.d.detailKey(keymap.Edit)
	assert.False(t, ok)
}
