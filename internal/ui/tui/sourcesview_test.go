// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// errDetails is the failure of a details read in the tests.
var errDetails = errors.New("database is locked")

// pressKey sends one key to the view, named as [tea.KeyPressMsg.String] names it.
func pressKey(s *sourcesState, key string) (tea.Cmd, bool) {
	return s.key(key)
}

// TestSourcesKeyMoves covers the list keys moving the focus between the cards and staying on
// the list at either end, and keys the view does not use being left to the model.
func TestSourcesKeyMoves(t *testing.T) {
	t.Parallel()

	// tests lists each run of keys with the card it focuses.
	tests := []struct {
		// name names the case.
		name string
		// keys are the keys pressed, in order.
		keys []string
		// want is the focused card.
		want int
	}{
		{name: "down", keys: []string{"j", "down"}, want: 2},
		{name: "up stops at the top", keys: []string{"j", "k", "up"}, want: 0},
		{name: "end", keys: []string{"G"}, want: 3},
		{name: "past the end", keys: []string{"end", "j", "pgdown"}, want: 3},
		{name: "home", keys: []string{"G", "g"}, want: 0},
		{name: "page up", keys: []string{"G", "pgup"}, want: 0},
		{name: "home key", keys: []string{"G", "home"}, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := testSources(t, boardLineup(&testedServer{err: nil, tests: 0}))

			for _, key := range tt.keys {
				cmd, ok := pressKey(s, key)
				require.True(t, ok)
				assert.Nil(t, cmd)
			}

			assert.Equal(t, tt.want, s.cursor)
		})
	}

	s := testSources(t, boardLineup(&testedServer{err: nil, tests: 0}))

	cmd, ok := pressKey(s, "q")
	assert.False(t, ok, "q is the model's")
	assert.Nil(t, cmd)
}

// TestSourcesKeyAdd covers n asking the model for the add source flow, from any card.
func TestSourcesKeyAdd(t *testing.T) {
	t.Parallel()

	s := testSources(t, boardLineup(&testedServer{err: nil, tests: 0}))

	cmd, ok := pressKey(s, addSourceKey)
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, addSourceMsg{}, cmd())
}

// TestSourcesRemoveDialog covers x opening the remove dialog on a server but not on the local
// files, the dialog taking every key but ctrl+c, and n and esc closing it without removing.
func TestSourcesRemoveDialog(t *testing.T) {
	t.Parallel()

	s, admin, _ := loggedSources(t, boardLineup(&testedServer{err: nil, tests: 0}))

	_, ok := pressKey(s, removeSourceKey)
	require.True(t, ok)
	assert.Empty(t, s.removing, "the local files cannot be removed")

	for _, closer := range []string{keymap.Cancel, keymap.Esc} {
		s.cursor = 2

		_, ok = pressKey(s, removeSourceKey)
		require.True(t, ok)
		require.Equal(t, designtest.ServerKey, s.removing)

		for _, key := range []string{"j", "t", "i", "q"} {
			cmd, taken := pressKey(s, key)
			assert.True(t, taken, "the dialog takes %s", key)
			assert.Nil(t, cmd)
		}

		assert.Equal(t, 2, s.cursor, "the cards wait for the dialog")

		cmd, taken := pressKey(s, keymap.Quit)
		assert.False(t, taken, "ctrl+c still quits")
		assert.Nil(t, cmd)

		cmd, taken = pressKey(s, closer)
		assert.True(t, taken)
		assert.Nil(t, cmd)
		assert.Empty(t, s.removing)
	}

	assert.Empty(t, admin.removed)
}

// TestSourcesOpen covers opening the view reading the details the cards show, with each
// server's address and user under its key, how each YouTube source signs in, leaving out one
// whose sign-in gofi cannot read, and a failed read of any part being logged while the cards
// keep the details they had.
func TestSourcesOpen(t *testing.T) {
	t.Parallel()

	s, admin, out := loggedSources(t, boardLineup(&testedServer{err: nil, tests: 0}))

	admin.accounts = []accounts.Account{
		{
			ID: 3, Kind: accounts.KindSubsonic, Name: boardServerName, URL: "https://music.home.lan", User: "nick",
			Server: "navidrome",
		},
		{ID: 4, Kind: accounts.KindPlex, Name: "Plex", URL: "https://plex.home.lan:32400", User: "", Server: ""},
		{
			ID: 5, Kind: accounts.KindYouTube, Name: "YouTube", URL: youtube.Home,
			Extra: map[string]string{"mode": "cookies", "browser": "firefox"},
		},
		{ID: 6, Kind: accounts.KindYouTube, Name: "Odd", URL: youtube.Home, Extra: map[string]string{"mode": "bogus"}},
	}
	admin.backend, admin.folders = keyringBackend, []string{"/music"}

	want := sourceDetails{
		servers: map[string]serverDetails{
			designtest.ServerKey: {url: "https://music.home.lan", user: "nick"},
			boardPlexKey:         {url: "https://plex.home.lan:32400", user: ""},
			"youtube:5":          {url: youtube.Home, user: ""},
			"youtube:6":          {url: youtube.Home, user: ""},
		},
		logins: map[string]youtube.Login{
			"youtube:5": {Cookies: &browsers.Cookies{Browser: "firefox", Profile: ""}, Channel: "", Google: false},
		},
		googles: map[string]bool{},
		backend: keyringBackend, folders: []string{"/music"},
	}

	cmd, ok := s.update(s.open()())
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, want, s.details)

	// fails lists a way to break each read, in order.
	fails := []func(){
		func() { admin.accountsErr = errDetails },
		func() { admin.backendErr = errDetails },
		func() { admin.foldersErr = errDetails },
	}

	for _, fail := range fails {
		fail()
		out.Reset()

		msg := s.open()()
		require.ErrorIs(t, msg.(sourceDetailsMsg).err, errDetails) //nolint:forcetypeassert // open delivers this type.

		_, ok = s.update(msg)
		require.True(t, ok)
		assert.Equal(t, want, s.details)
		assert.Contains(t, out.String(), "could not read the source details")
	}

	_, ok = s.update(tea.FocusMsg{})
	assert.False(t, ok, "other messages are the model's")
}

// TestSourcesFocused covers the cursor being kept on the list as sources leave it, and an empty
// list having no focused source.
func TestSourcesFocused(t *testing.T) {
	t.Parallel()

	s := testSources(t, boardLineup(&testedServer{err: nil, tests: 0}))
	s.cursor = 9

	src, ok := s.focused()
	require.True(t, ok)
	assert.Equal(t, boardPlexKey, src.Key)
	assert.Equal(t, 3, s.cursor)

	empty := testSources(t, nil)
	empty.cursor = 2

	_, ok = empty.focused()
	assert.False(t, ok)
	assert.Zero(t, empty.cursor)

	for _, key := range []string{testSourceKey, inSearchKey, removeSourceKey, "enter"} {
		cmd, taken := pressKey(empty, key)
		assert.True(t, taken)
		assert.Nil(t, cmd, "%s does nothing without sources", key)
	}

	assert.Empty(t, empty.removing)
	assert.Equal(t, sources.LocalKey, boardLineup(nil)[0].Key)
}
