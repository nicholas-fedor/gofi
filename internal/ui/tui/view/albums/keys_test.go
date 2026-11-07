// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/ui/tui/view/mocks"
)

// TestKeyMoves covers the movement keys moving the cursor within the listing, page keys included.
// The end key reaches the last album of the total.
func TestKeyMoves(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	s.albums.Point(0)

	// steps lists each key with where the cursor should be after it.
	steps := []struct {
		key    string
		cursor int
	}{
		{"j", 1},
		{keymap.Down, 2},
		{"k", 1},
		{"pgdown", 1 + fullRows},
		{"pgup", 1},
		{"G", designtest.AlbumsCount - 1},
		{"j", designtest.AlbumsCount - 1},
		{"g", 0},
		{"k", 0},
	}

	for _, step := range steps {
		cmd, ok := s.Key(step.key, "")
		require.True(t, ok, step.key)
		settle(t, s, cmd)

		assert.Equal(t, step.cursor, s.Cursor(), step.key)
	}
}

// TestKeyDropsHeldAlbum covers a key that moves the cursor while the local files are listed again,
// which puts the cursor where the user wants it rather than back on its album.
func TestKeyDropsHeldAlbum(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	s.held = "7"

	_, ok := s.Key(keymap.Down, "")
	require.True(t, ok)

	assert.Empty(t, s.held)
	assert.Equal(t, designtest.AlbumsCursor+1, s.Cursor())
}

// TestKeyOpens covers enter opening the album detail of the album under the cursor, which asks
// for its tracks, and esc closing it. Enter opens nothing while the cursor is on no loaded album
// or there is no source.
func TestKeyOpens(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	cmd, ok := s.Key(keymap.Enter, "")
	require.True(t, ok)
	require.NotNil(t, cmd, "the detail asks for the album's tracks")

	album, open := s.detail.Album()
	require.True(t, open)
	assert.Equal(t, designtest.BoardAlbums()[designtest.AlbumsCursor], album)

	_, ok = s.Key(keymap.Esc, "")
	require.True(t, ok)

	_, open = s.detail.Album()
	assert.False(t, open)

	lineupOf(s).list = nil

	cmd, _ = s.Key(keymap.Enter, "")
	assert.Nil(t, cmd, "there is no source")

	empty, _ := newState(t, &designtest.AlbumsBrowser{}, nil)

	cmd, _ = empty.Key(keymap.Enter, "")
	assert.Nil(t, cmd, "no album has loaded")
}

// TestKeyAdds covers adding the album under the cursor to the queue:
//   - a and A add it through the caller's load, which reports for the active source in the
//     current generation.
//   - a refused add.
//   - nothing while the cursor is on no loaded album or there is no source.
func TestKeyAdds(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{
		Listing: designtest.BoardAlbums(), Total: designtest.AlbumsCount, Tracks: designtest.DetailTracks(),
	}
	s, lineup := newState(t, files, nil)
	settle(t, s, s.Load())

	ctrl := viewmocks.NewMockPlayer(t)
	s.rt.Player = ctrl
	items := playback.QueueOf(designtest.DetailTracks())

	ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Twice()
	ctrl.EXPECT().Add(mock.Anything, items).Return(errRefused).Once()

	for _, key := range []string{keymap.Add, keymap.AddAlbum} {
		cmd, ok := s.Key(key, "")
		require.True(t, ok)
		require.NotNil(t, cmd)
		assert.Equal(t, loadedMsg{err: nil, actErr: nil, key: source.LocalKey, gen: lineup.gen}, cmd())
	}

	cmd, _ := s.Key(keymap.AddAlbumShift, "")
	msg, ok := cmd().(loadedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.actErr, errRefused)
	assert.Equal(t, []string{"0", "0", "0"}, files.Refs)

	files.Err = errRefused

	msg, ok = s.add()().(loadedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRefused, "the tracks did not load")

	s.albums.Point(designtest.AlbumsCount - 1)
	assert.Nil(t, s.add(), "the last page has not loaded")

	lineupOf(s).list = nil
	assert.Nil(t, s.add())
}

// TestGridKey covers the keys of the grid and the list:
//   - the view toggle key shows the grid and asks for the cards it shows.
//   - the movement keys move between its cards while it shows.
//   - the list leaves the arrows to the TUI, which seeks with them.
//   - the keys neither binds are left to the TUI.
func TestGridKey(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	cmd, ok := s.Key(keymap.ViewToggle, "")
	require.True(t, ok)
	assert.Nil(t, cmd, "the cards in view have loaded")
	assert.True(t, s.GridOn())

	cmd, ok = s.Key("right", "")
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, designtest.AlbumsCursor+1, s.Cursor())

	_, ok = s.Key(keymap.ViewToggle, "")
	require.True(t, ok)

	_, ok = s.Key("right", "")
	assert.False(t, ok, "the list's arrows seek")

	_, ok = s.Key(keymap.Space, "")
	assert.False(t, ok, "space is the TUI's")
}

// TestDetailSourceKeys covers [ and ] asking for another source while the album detail shows,
// which the view's source picker answers.
func TestDetailSourceKeys(t *testing.T) {
	t.Parallel()

	s := openedDetail(t)

	cmd, ok := s.Key(keymap.NextSource, "")
	require.True(t, ok)
	assert.Equal(t, view.ActivateSourceMsg{Key: "", Step: 1}, cmd())

	_, ok = s.Key("x", "x")
	assert.False(t, ok, "a key the detail leaves goes no further")
}
