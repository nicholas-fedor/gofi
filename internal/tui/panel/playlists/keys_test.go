// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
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

// TestFavoritesKeys covers the keys of Favorites' rows. Enter on an album asks to open its detail,
// and on an artist to open its albums. x asks to unmark the favorite under the cursor. Enter on a
// track is the detail's own, which plays from it.
func TestFavoritesKeys(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 0)
	favs := playlists.BoardFavorites()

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
		{view.UnfavorMsg{Favorite: favs[0]}, "x unmarks", keymap.Remove, 0},
	}

	for _, tt := range tests {
		r.s.detail.list.Pos.Cursor = tt.row

		ok, msgs := viewKey(t, r, tt.key)
		assert.True(t, ok, tt.name)
		assert.Equal(t, []tea.Msg{tt.want}, msgs, tt.name)
	}

	r.s.detail.list.Pos.Cursor = 0

	_, ok := r.s.viewKey(keymap.Enter)
	assert.False(t, ok, "enter on a track is the open's own")

	_, ok = r.s.viewKey(keymap.Edit)
	assert.False(t, ok, "Favorites keeps its name")

	r.ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(nil).Once()

	cmd, ok := r.s.Key(keymap.Enter, "")
	require.True(t, ok)
	assert.Empty(t, settle(t, r.s, cmd))

	r.s.detail.list.Pos.Cursor = len(favs)

	ok, msgs := viewKey(t, r, keymap.Remove)
	assert.True(t, ok, "x on no row is still Favorites' key")
	assert.Empty(t, msgs)

	_, ok = r.s.viewKey(keymap.Enter)
	assert.False(t, ok)
}

// TestStationKeys covers enter on a station of Favorites and on a station's play of Recently
// played, each of which plays the station the user added. A station that is gone plays nothing and
// fails as the runtime's calls report it, and a view that keeps no stations does nothing.
func TestStationKeys(t *testing.T) {
	t.Parallel()

	favs := playlists.BoardFavorites()
	recent := playlists.BoardPlays().Plays

	for _, tt := range []struct {
		name      string
		ref       string
		list, row int
	}{
		{"a favorite station", favs[3].Ref, 0, 3},
		{"a station's play", recent[2].Ref, 1, 2},
	} {
		r := builtinRig(t, tt.list)
		kept := &fakeStations{ref: tt.ref}
		r.s.deps.Stations = kept
		r.s.detail.list.Pos.Cursor = tt.row

		r.ctrl.EXPECT().Play(mock.Anything, []queue.Item{stations.Item(boardStation, boardStationURL, "", 0)}, 0).
			Return(nil).Once()

		ok, msgs := viewKey(t, r, keymap.Enter)
		assert.True(t, ok, tt.name)
		assert.Empty(t, msgs, tt.name)

		kept.ref = ""

		ok, msgs = viewKey(t, r, keymap.Enter)
		assert.True(t, ok, tt.name)
		require.Len(t, msgs, 1, tt.name)
		failed, isCall := msgs[0].(calledMsg)
		require.True(t, isCall, tt.name)
		require.ErrorIs(t, failed.err, stations.ErrGone, tt.name)

		r.s.deps.Stations = nil

		ok, msgs = viewKey(t, r, keymap.Enter)
		assert.True(t, ok, tt.name)
		assert.Empty(t, msgs, "%s: no stations, no play", tt.name)
	}
}

// TestRecentKeys covers x on a station's play of Recently played, which unmarks nothing there.
func TestRecentKeys(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 1)
	r.s.detail.list.Pos.Cursor = 2

	_, ok := r.s.viewKey(keymap.Remove)
	assert.False(t, ok, "a play is no favorite to unmark")
}

// TestDetailKeyRouting covers the detail keys left to the detail's own: another source's
// playlist edits nothing, and neither does one of gofi's while it keeps no playlists.
func TestDetailKeyRouting(t *testing.T) {
	t.Parallel()

	liked := likedRig(t)

	_, ok := liked.s.detailKey(keymap.Edit)
	assert.False(t, ok)

	late := builtinRig(t, playlists.OwnCursor)
	late.s.deps.Library = nil

	_, ok = late.s.detailKey(keymap.Edit)
	assert.False(t, ok)
}

// TestListKeys covers the keys of the list. The list keys move the cursor and load the pages it
// reaches. Enter opens the detail of the playlist under the cursor. The view toggle key shows the
// grid, whose keys move between its cards. The detail takes the keys while it shows.
func TestListKeys(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	cmd, ok := r.s.Key(keymap.Down, "")
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 1, r.s.playlists.Cursor())

	_, ok = r.s.viewKey(keymap.Down)
	assert.False(t, ok, "the list's keys come after the global keys")

	ok, _ = viewKey(t, r, keymap.ViewToggle)
	assert.True(t, ok)
	require.True(t, r.s.GridOn())

	ok, _ = viewKey(t, r, keymap.Right)
	assert.True(t, ok)
	assert.Equal(t, 2, r.s.playlists.Cursor(), "the grid moves between its cards")

	cmd, ok = r.s.Key(keymap.Enter, "")
	assert.True(t, ok)
	settle(t, r.s, cmd)
	require.True(t, r.s.Detailed())

	_, ok = r.s.gridKey(keymap.ViewToggle)
	assert.False(t, ok, "the open takes the keys")
}

// TestRefreshKey covers ctrl+r refreshing the view's own source, which drops what its browser keeps
// and lists it again, in place of the active source the TUI would refresh.
func TestRefreshKey(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	cmd, ok := r.s.Key(keymap.Refresh, "")
	require.True(t, ok)
	assert.NotNil(t, cmd)
	assert.Equal(t, []string{accounts.YouTubeKey}, r.lineup.refreshed)
}
