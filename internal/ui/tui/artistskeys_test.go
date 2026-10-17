// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// artistsMezzanineItems returns the queue items of the tracks of Mezzanine, in order, each
// knowing where it sits on the album.
func artistsMezzanineItems() []playback.Item {
	return albumQueue(artistsMezzanineTracks())
}

// TestArtistsKeyClaims covers the view taking the list keys and the arrows, and leaving the
// global, playback and source keys to the model.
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
		{"[", false},
		{"]", false},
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

	s, _ := newArtistsTest(t, artistsRows(36), artistsBoardBrowser())

	for _, tt := range tests {
		_, taken := s.key(tt.key)
		assert.Equal(t, tt.taken, taken, tt.key)
	}
}

// TestArtistsFocusKeys covers right moving into a column only once it holds rows, left and esc
// moving back, and the ends staying put.
func TestArtistsFocusKeys(t *testing.T) {
	t.Parallel()

	s, _ := newArtistsTest(t, artistsRows(36), artistsBoardBrowser())
	right, left := "right", "left"
	esc := keymap.Esc

	settleArtists(t, s, s.open())
	pressArtists(t, s, right)
	assert.Equal(t, artistsPaneArtists, s.focus, "Air has no albums to move into")

	pressArtists(t, s, left)
	assert.Equal(t, artistsPaneArtists, s.focus)

	s, _, _ = artistsBoardState(t)

	pressArtists(t, s, right)
	assert.Equal(t, artistsPaneTracks, s.focus)

	pressArtists(t, s, right)
	assert.Equal(t, artistsPaneTracks, s.focus, "the Tracks column is the last")

	pressArtists(t, s, "G")
	assert.Equal(t, 10, s.trackList.Cursor)

	pressArtists(t, s, esc, esc)
	assert.Equal(t, artistsPaneArtists, s.focus)

	_, taken := s.key(esc)
	assert.False(t, taken, "esc in the Artists column is the model's")

	pressArtists(t, s, "k", "j")
	pressArtists(t, s, right, right)
	assert.Equal(t, artistsPaneAlbums, s.focus, "Blue Lines, picked again, has no tracks to move into")
}

// TestArtistsPlay covers enter on an artist moving into its albums, on an album playing the
// album from its first track, and on a track playing the album from that track.
func TestArtistsPlay(t *testing.T) {
	t.Parallel()

	s, ctrl, _ := artistsBoardState(t)
	items := artistsMezzanineItems()

	ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once()

	msgs := pressArtists(t, s, keymap.Enter)
	require.Len(t, msgs, 1)
	assert.Equal(t, tracksMsg{loadErr: nil, playErr: nil, key: s.sourceKey, gen: s.gen}, msgs[0])

	ctrl.EXPECT().Play(mock.Anything, items, 5).Return(nil).Once()

	pressArtists(t, s, "right")
	assert.Empty(t, pressArtists(t, s, "G", "k", "k", "k", "k",
		"k", keymap.Enter))

	s.focus = artistsPaneArtists
	assert.Empty(t, pressArtists(t, s, keymap.Enter))
	assert.Equal(t, artistsPaneAlbums, s.focus)
}

// TestArtistsAdd covers a and A adding every album of the artist, the album, the track, or the
// track's album, as the column in focus has it.
func TestArtistsAdd(t *testing.T) {
	t.Parallel()

	s, ctrl, _ := artistsBoardState(t)
	items := artistsMezzanineItems()

	ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Times(5)
	ctrl.EXPECT().Add(mock.Anything, items[:1]).Return(nil).Once()

	pressArtists(t, s, "a", "A")

	pressArtists(t, s, "right", "a", "A")

	s.focus = artistsPaneArtists
	pressArtists(t, s, "a", "A")
}

// TestArtistsKeyFailures covers the controller refusing tracks a key hands it, which comes
// back as an errMsg, and a failure to load an album, which comes back in a tracksMsg.
func TestArtistsKeyFailures(t *testing.T) {
	t.Parallel()

	s, ctrl, files := artistsBoardState(t)

	ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(errWindowLoad).Once()

	pressArtists(t, s, "right")
	msgs := pressArtists(t, s, "a")
	require.Len(t, msgs, 1)

	refused, ok := msgs[0].(errMsg)
	require.True(t, ok)
	require.ErrorIs(t, refused.err, errWindowLoad)

	files.err = errWindowLoad
	s.focus = artistsPaneAlbums

	msgs = pressArtists(t, s, keymap.Enter)
	require.Len(t, msgs, 1)

	failed, ok := msgs[0].(tracksMsg)
	require.True(t, ok)
	require.ErrorIs(t, failed.loadErr, errWindowLoad)
	assert.NoError(t, failed.playErr)
}

// TestArtistsKeysOnNothing covers enter, a and A doing nothing while the cursor is on nothing
// loaded, in every column.
func TestArtistsKeysOnNothing(t *testing.T) {
	t.Parallel()

	s, _ := newArtistsTest(t, artistsRows(36), artistsBoardBrowser())

	for _, pane := range []artistsPane{artistsPaneArtists, artistsPaneAlbums, artistsPaneTracks} {
		s.focus = pane

		for _, key := range []string{keymap.Enter, keymap.Add, keymap.AddAlbum} {
			cmd, taken := s.key(key)
			assert.True(t, taken)
			assert.Nil(t, cmd, "%s in column %d", key, pane)
		}

		cmd, _ := s.key("j")
		assert.Nil(t, cmd)
	}

	files := artistsBoardBrowser()
	files.artists[0].Ref = ""
	files.albums[""] = []sources.Album{{Title: "Untitled"}}

	s, _ = newArtistsTest(t, artistsRows(36), files)
	settleArtists(t, s, s.open())

	assert.Empty(t, s.artist.ref, "an artist without a Ref picks nothing")
	assert.Empty(t, pressArtists(t, s, "a"))
	assert.Empty(t, files.albumQueries)
}
