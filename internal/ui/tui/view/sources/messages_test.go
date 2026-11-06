// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"
	"testing"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	subsonickind "github.com/nicholas-fedor/gofi/internal/source/kinds/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// errDetails is the failure of a details read in the tests.
var errDetails = errors.New("database is locked")

// TestSourcesOpen covers opening the view, which reads the details the cards show:
//   - each server's address and user under its key.
//   - how each YouTube source signs in, leaving out one whose sign-in gofi cannot read.
//   - a failed read of any part, which is logged while the cards keep the details they had.
func TestSourcesOpen(t *testing.T) {
	t.Parallel()

	s, _, admin, out := newTestState(t, boardList(&designtest.TestedServer{Err: nil, Tests: 0}))

	admin.Listed = []accounts.Account{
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
	admin.Setting, admin.Music = secrets.BackendKeyring, []string{"/music"}

	want := details{
		servers: map[string]Server{
			designtest.ServerKey: {URL: "https://music.home.lan", User: "nick", Method: subsonickind.MethodPassword},
			designtest.PlexKey:   {URL: "https://plex.home.lan:32400", User: "", Method: ""},
			"youtube:5":          {URL: youtube.Home, User: "", Method: ""},
			"youtube:6":          {URL: youtube.Home, User: "", Method: ""},
		},
		logins: map[string]youtubekind.Login{
			"youtube:5": {Cookies: &browsers.Cookies{Browser: "firefox", Profile: ""}, Channel: "", Google: false},
		},
		googles: map[string]bool{},
		backend: secrets.BackendKeyring, folders: []string{"/music"},
	}

	cmd, ok := s.Update(s.Open()())
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, want, s.details)

	// fails lists a way to break each read, in order.
	fails := []func(){
		func() { admin.AccountsErr = errDetails },
		func() { admin.BackendErr = errDetails },
		func() { admin.FoldersErr = errDetails },
	}

	for _, fail := range fails {
		fail()
		out.Reset()

		msg := s.Open()()
		require.ErrorIs(t, msg.(detailsMsg).err, errDetails) //nolint:forcetypeassert // Open delivers this type.

		_, ok = s.Update(msg)
		require.True(t, ok)
		assert.Equal(t, want, s.details)
		assert.Contains(t, out.String(), "could not read the source details")
	}

	_, ok = s.Update(tea.FocusMsg{})
	assert.False(t, ok, "other messages are the caller's")
}
