// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// loadedMsg is how the test's load reports loading the tracks a key acts on and handing them
// to the controller, as the caller's load does.
type loadedMsg struct {
	// loadErr is why the tracks could not be loaded, or nil.
	loadErr error
	// playErr is why the controller refused them, or nil.
	playErr error
	// key is the key of the source the tracks were asked of.
	key string
	// gen is the generation the key was pressed in.
	gen uint64
}

// failMsg is how the test's call reports a controller call's failure.
type failMsg struct {
	// err is the failure.
	err error
}

// artistsMezzanineItems returns the queue items of the tracks of Mezzanine, in order, each with
// its place on the album.
func artistsMezzanineItems() []queue.Item {
	return queue.Of(library.MezzanineTracks())
}

// pressArtists sends key presses to the view and runs every command each one starts.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - keys: the key presses, as [tea.KeyPressMsg.String] names them, in order.
//
// Returns:
//   - []tea.Msg: the messages that were not the view's, in order.
func pressArtists(t *testing.T, s *State, keys ...string) []tea.Msg {
	t.Helper()

	others := make([]tea.Msg, 0, len(keys))

	for _, key := range keys {
		cmd, ok := s.Key(key, "")
		require.True(t, ok, "the view takes %s", key)

		others = append(others, settleArtists(t, s, cmd)...)
	}

	return others
}

// TestArtistsKeyClaims covers the view taking the list keys, the arrows and the source keys, and
// leaving the global and playback keys to the TUI.
func TestArtistsKeyClaims(t *testing.T) {
	t.Parallel()

	// tests lists a key press and whether the view takes it.
	tests := []struct {
		// key is the key press, as [tea.KeyPressMsg.String] names it.
		key string
		// taken reports whether the view takes it.
		taken bool
	}{
		{"j", true},
		{"k", true},
		{"g", true},
		{"G", true},
		{keymap.Up, true},
		{keymap.Down, true},
		{"home", true},
		{"end", true},
		{"pgup", true},
		{"pgdown", true},
		{"left", true},
		{"right", true},
		{keymap.Enter, true},
		{"a", true},
		{"A", true},
		{"1", false},
		{"/", false},
		{"[", true},
		{"]", true},
		{"n", false},
		{"p", false},
		{"s", false},
		{"q", false},
		{"+", false},
		{keymap.Space, false},
		{"shift+left", false},
		{keymap.Refresh, false},
		{keymap.Esc, false},
	}

	s, _ := newArtistsTest(t, boardRows, library.ArtistsBoard())

	for _, tt := range tests {
		_, taken := s.Key(tt.key, "")
		assert.Equal(t, tt.taken, taken, tt.key)
	}
}

// TestArtistsFocusKeys covers the keys that move the focus:
//   - right moves into a column only once it holds rows.
//   - left and esc move back.
//   - left in the first column and right in the last move nothing.
func TestArtistsFocusKeys(t *testing.T) {
	t.Parallel()

	s, _ := newArtistsTest(t, boardRows, library.ArtistsBoard())
	right, left := "right", "left"
	esc := keymap.Esc

	settleArtists(t, s, openActive(s))
	pressArtists(t, s, right)
	assert.Equal(t, paneArtists, s.focus, "Air has no albums to move into")

	pressArtists(t, s, left)
	assert.Equal(t, paneArtists, s.focus)

	s, _, _ = artistsBoardState(t)

	pressArtists(t, s, right)
	assert.Equal(t, paneTracks, s.focus)

	pressArtists(t, s, right)
	assert.Equal(t, paneTracks, s.focus, "the Tracks column is the last")

	pressArtists(t, s, "G")
	assert.Equal(t, 10, s.trackList.Cursor)

	pressArtists(t, s, esc, esc)
	assert.Equal(t, paneArtists, s.focus)

	_, taken := s.Key(esc, "")
	assert.False(t, taken, "esc in the Artists column is the model's")

	pressArtists(t, s, "k", "j")
	pressArtists(t, s, right, right)
	assert.Equal(t, paneAlbums, s.focus, "Blue Lines, picked again, has no tracks to move into")
}

// TestArtistsPlay covers enter:
//   - on an artist, it moves into its albums.
//   - on an album, it plays the album from its first track.
//   - on a track, it plays the album from that track.
func TestArtistsPlay(t *testing.T) {
	t.Parallel()

	s, ctrl, _ := artistsBoardState(t)
	items := artistsMezzanineItems()

	ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once()

	msgs := pressArtists(t, s, keymap.Enter)
	require.Len(t, msgs, 1)
	assert.Equal(t, loadedMsg{loadErr: nil, playErr: nil, key: s.artists.Key(), gen: s.artists.Gen()}, msgs[0])

	ctrl.EXPECT().Play(mock.Anything, items, 5).Return(nil).Once()

	pressArtists(t, s, "right")
	assert.Empty(t, pressArtists(t, s, "G", "k", "k", "k", "k",
		"k", keymap.Enter))

	s.focus = paneArtists
	assert.Empty(t, pressArtists(t, s, keymap.Enter))
	assert.Equal(t, paneAlbums, s.focus)
}

// TestArtistsAdd covers a and A adding every album of the artist, the album, the track, or the
// track's album, as the column in focus has it. An artist's add lists the albums in the order the
// view is given. A press on the artist being added lets the add go on.
func TestArtistsAdd(t *testing.T) {
	t.Parallel()

	t.Run("columns", func(t *testing.T) {
		t.Parallel()

		s, ctrl, _ := artistsBoardState(t)
		items := artistsMezzanineItems()

		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Times(5)
		ctrl.EXPECT().Add(mock.Anything, items[:1]).Return(nil).Once()

		pressArtists(t, s, "a", "A")

		pressArtists(t, s, "right", "a", "A")

		s.focus = paneArtists
		pressArtists(t, s, "a", "A")
	})

	t.Run("artist", func(t *testing.T) {
		t.Parallel()

		s, _, files := artistsBoardState(t)
		s.albumOrder = func() catalog.AlbumSort { return catalog.SortName }
		s.focus = paneArtists

		listing, ok := s.Key("a", "")
		require.True(t, ok)
		require.NotNil(t, listing)

		listed := listing()
		require.NotEmpty(t, files.AlbumQueries)
		assert.Equal(t, catalog.SortName, files.AlbumQueries[len(files.AlbumQueries)-1].Sort)

		next, ok := s.Update(listed)
		require.True(t, ok)
		require.NotNil(t, next, "the first album's add starts")

		again, ok := s.Key("A", "")
		assert.True(t, ok)
		assert.Nil(t, again, "the same artist goes on")
	})
}

// TestArtistsKeyFailures covers the controller refusing the tracks a key passes to it, which
// comes back as the call's failure. It also covers a failure to load an album, which comes back
// from the load.
func TestArtistsKeyFailures(t *testing.T) {
	t.Parallel()

	s, ctrl, files := artistsBoardState(t)

	ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(errWindowLoad).Once()

	pressArtists(t, s, "right")
	msgs := pressArtists(t, s, "a")
	require.Len(t, msgs, 1)

	refused, ok := msgs[0].(failMsg)
	require.True(t, ok)
	require.ErrorIs(t, refused.err, errWindowLoad)

	files.Err = errWindowLoad
	s.focus = paneAlbums

	msgs = pressArtists(t, s, keymap.Enter)
	require.Len(t, msgs, 1)

	failed, ok := msgs[0].(loadedMsg)
	require.True(t, ok)
	require.ErrorIs(t, failed.loadErr, errWindowLoad)
	assert.NoError(t, failed.playErr)
}

// TestArtistsKeysOnNothing covers enter, a and A doing nothing while the cursor is on nothing
// loaded, in every column.
func TestArtistsKeysOnNothing(t *testing.T) {
	t.Parallel()

	s, _ := newArtistsTest(t, boardRows, library.ArtistsBoard())

	for _, pane := range []pane{paneArtists, paneAlbums, paneTracks} {
		s.focus = pane

		for _, key := range []string{keymap.Enter, keymap.Add, keymap.AddAlbum} {
			cmd, taken := s.Key(key, "")
			assert.True(t, taken)
			assert.Nil(t, cmd, "%s in column %d", key, pane)
		}

		cmd, _ := s.Key("j", "")
		assert.Nil(t, cmd)
	}

	files := library.ArtistsBoard()
	files.ArtistList[0].Ref = ""
	files.AlbumLists[""] = []catalog.Album{{Title: "Untitled"}}

	s, _ = newArtistsTest(t, boardRows, files)
	settleArtists(t, s, openActive(s))

	assert.Empty(t, s.artist.ref, "an artist without a Ref picks nothing")
	assert.Empty(t, pressArtists(t, s, "a"))
	assert.Empty(t, files.AlbumQueries)
}
