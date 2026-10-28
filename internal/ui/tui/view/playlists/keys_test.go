// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/grid"
)

// TestFavoritesKeys covers the keys of Favorites' rows: enter on a station asks to play it, on an
// album to open its detail and on an artist to open its albums, x asks to unmark the favorite
// under the cursor, and enter on a track is the detail's own, which plays from it.
func TestFavoritesKeys(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 0)
	favs := designtest.BoardFavorites()

	// tests lists the rows with the key pressed on each and the ask it gives.
	tests := []struct {
		want tea.Msg
		name string
		key  string
		row  int
	}{
		{StationAskMsg{Ref: favs[3].Ref}, "a station plays", keymap.Enter, 3},
		{AlbumAskMsg{Favorite: favs[1]}, "an album opens", keymap.Enter, 1},
		{view.OpenArtistMsg{Artist: media.Artist{
			Source: designtest.ServerKey, Ref: favs[4].Ref, Name: "Massive Attack", Albums: 0,
		}}, "an artist opens", keymap.Enter, 4},
		{UnfavorAskMsg{Favorite: favs[0]}, "x unmarks", removeKey, 0},
	}

	for _, tt := range tests {
		r.s.detail.list.Pos.Cursor = tt.row

		ok, msgs := viewKey(t, r, tt.key)
		assert.True(t, ok, tt.name)
		assert.Equal(t, []tea.Msg{tt.want}, msgs, tt.name)
	}

	r.s.detail.list.Pos.Cursor = 0

	_, ok := r.s.ViewKey(keymap.Enter)
	assert.False(t, ok, "enter on a track is the open's own")

	_, ok = r.s.ViewKey(renamePlaylistKey)
	assert.False(t, ok, "Favorites keeps its name")

	r.ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(nil).Once()

	cmd, ok := r.s.Key(keymap.Enter)
	require.True(t, ok)
	assert.Empty(t, settle(t, r.s, cmd))

	r.s.detail.list.Pos.Cursor = len(favs)

	ok, msgs := viewKey(t, r, removeKey)
	assert.True(t, ok, "x on no row is still Favorites' key")
	assert.Empty(t, msgs)

	_, ok = r.s.ViewKey(keymap.Enter)
	assert.False(t, ok)
}

// TestRecentKeys covers enter on a station's play of Recently played, which asks to play the
// station again, and x, which unmarks nothing there.
func TestRecentKeys(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 1)
	r.s.detail.list.Pos.Cursor = 2

	ok, msgs := viewKey(t, r, keymap.Enter)
	assert.True(t, ok)
	assert.Equal(t, []tea.Msg{StationAskMsg{Ref: designtest.BoardPlays().Plays[2].Ref}}, msgs)

	_, ok = r.s.ViewKey(removeKey)
	assert.False(t, ok, "a play is no favorite to unmark")
}

// TestDetailKeyRouting covers the detail keys left to the detail's own: another source's
// playlist edits nothing, and neither does one of gofi's while it keeps no playlists.
func TestDetailKeyRouting(t *testing.T) {
	t.Parallel()

	liked := likedRig(t)

	_, ok := liked.s.detailKey(renamePlaylistKey)
	assert.False(t, ok)

	late := builtinRig(t, designtest.OwnCursor)
	late.s.deps.Library = nil

	_, ok = late.s.detailKey(renamePlaylistKey)
	assert.False(t, ok)
}

// TestListKeys covers the keys of the list: the list keys move the cursor and load the pages it
// reaches, enter opens the detail of the playlist under the cursor, and the view toggle key shows
// the grid, whose keys move between its cards, while the detail takes the keys while it shows.
func TestListKeys(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	cmd, ok := r.s.Key(keymap.Down)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 1, r.s.playlists.Cursor())

	_, ok = r.s.ViewKey(keymap.Down)
	assert.False(t, ok, "the list's keys come after the global keys")

	ok, _ = viewKey(t, r, grid.ViewToggleKey)
	assert.True(t, ok)
	require.True(t, r.s.GridOn())

	ok, _ = viewKey(t, r, keymap.Right)
	assert.True(t, ok)
	assert.Equal(t, 2, r.s.playlists.Cursor(), "the grid moves between its cards")

	cmd, ok = r.s.Key(keymap.Enter)
	assert.True(t, ok)
	settle(t, r.s, cmd)
	require.True(t, r.s.Detailed())

	_, ok = r.s.GridKey(grid.ViewToggleKey)
	assert.False(t, ok, "the open takes the keys")
}
