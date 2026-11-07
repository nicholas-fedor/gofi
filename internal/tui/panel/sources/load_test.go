// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
	"testing"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// errDetails is the failure of a details read in the tests.
var errDetails = errors.New("database is locked")

// TestSourcesOpen covers opening the view, which reads the details the cards show:
//   - each server's address and user under its key.
//   - how each YouTube source signs in, leaving out one whose sign-in gofi cannot read.
//   - a failed read of any part, which is logged while the cards keep the details they had.
func TestSourcesOpen(t *testing.T) {
	t.Parallel()

	s, _, admin, out := newTestState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))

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
			designtest.ServerKey: {URL: "https://music.home.lan", User: "nick", Method: signin.MethodPassword},
			accountstest.PlexKey: {URL: "https://plex.home.lan:32400", User: "", Method: ""},
			"youtube:5":          {URL: youtube.Home, User: "", Method: ""},
			"youtube:6":          {URL: youtube.Home, User: "", Method: ""},
		},
		logins: map[string]youtubelogin.Login{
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

// TestLandAccount covers what an account dialog did reaching the view: an added server joins the
// sources with its album count, a server signed in to again takes its place and, as the active
// source, asks to be listed again, a renamed source takes its new name, and a failure is logged
// unless its dialog stopped it as it closed. A message of no dialog is left.
func TestLandAccount(t *testing.T) {
	t.Parallel()

	s, lineup, _, logs := newTestState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))

	added := source.Connection{Key: "subsonic:8", Name: "Den", Kind: "subsonic", Label: "Subsonic"}

	cmd, ok := s.Update(signindialog.ServerAddedMsg{Err: nil, Owner: nil, Conn: added, Albums: 12, Gen: 0, Relinked: false})
	require.True(t, ok)
	assert.NotNil(t, cmd)
	assert.Equal(t, 12, lineup.albums["subsonic:8"])
	assert.Contains(t, s.Sources(), sourcecard.Source{Key: "subsonic:8", Name: "Den", Kind: "subsonic", Label: "Subsonic"})

	lineup.active = designtest.ServerKey
	again := source.Connection{Key: designtest.ServerKey, Name: "Zed", Kind: "subsonic", Label: "Subsonic"}

	cmd, ok = s.Update(signindialog.ServerAddedMsg{Err: nil, Owner: nil, Conn: again, Albums: signindialog.NoCount, Gen: 0, Relinked: true})
	require.True(t, ok)
	assert.Contains(t, delivered(cmd), tea.Msg(panel.RefreshMsg{}), "the active source is listed again")

	_, ok = s.Update(signindialog.SourceRenamedMsg{Err: nil, Key: designtest.ServerKey, Name: "Attic"})
	require.True(t, ok)

	renamed, _ := lineup.Connection(designtest.ServerKey)
	assert.Equal(t, "Attic", renamed.Name)

	_, ok = s.Update(signindialog.ServerAddedMsg{Err: context.Canceled, Albums: signindialog.NoCount})
	require.True(t, ok)
	assert.NotContains(t, logs.String(), "could not add the source", "a dialog that stopped its call logs nothing")

	_, ok = s.Update(signindialog.SourceEditedMsg{Err: errWrite})
	require.True(t, ok)
	assert.Contains(t, logs.String(), "could not edit the source")

	_, ok = s.Update(tea.KeyPressMsg{})
	assert.False(t, ok)
}

// delivered returns what a command delivers, each command of a batch in turn, without handing the
// view any of it.
//
// Parameters:
//   - cmd: the command.
//
// Returns:
//   - []tea.Msg: the messages.
func delivered(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()

	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}

	var all []tea.Msg

	for _, each := range batch {
		all = append(all, delivered(each)...)
	}

	return all
}

// TestKeptGoogleDetails covers the Google sign-in a YouTube source keeps while it uses only its
// browser's cookies: the details record it by key, and a source that keeps none is left out.
func TestKeptGoogleDetails(t *testing.T) {
	t.Parallel()

	s, _, admin, _ := newTestState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))
	google := []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken}
	cookies := map[string]string{"mode": "cookies", "browser": "firefox"}

	admin.Listed = []accounts.Account{
		{ID: 5, Kind: accounts.KindYouTube, Name: "YouTube", URL: youtube.Home, Extra: cookies, Fields: google},
		{ID: 6, Kind: accounts.KindYouTube, Name: "Other", URL: youtube.Home, Extra: cookies},
	}

	_, ok := s.Update(s.Open()())
	require.True(t, ok)
	assert.Equal(t, map[string]bool{"youtube:5": true}, s.details.googles)

	firefox := youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "firefox", Profile: ""}, Channel: "", Google: false}

	for key, kept := range map[string]bool{"youtube:5": true, "youtube:6": false} {
		login, keeps := s.YouTubeLogin(key)
		assert.Equal(t, firefox, login, key)
		assert.Equal(t, kept, keeps, key)
	}
}

// TestServerMethods covers the sign-in method the details record for each server: a Subsonic
// server's from the credentials it keeps, an API key or a password's, and none for another kind.
func TestServerMethods(t *testing.T) {
	t.Parallel()

	s, _, admin, _ := newTestState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))

	admin.Listed = []accounts.Account{
		{ID: 3, Kind: accounts.KindSubsonic, Name: "Key", URL: "https://music.home.lan", Fields: []string{"apikey"}},
		{
			ID: 4, Kind: accounts.KindSubsonic, Name: "Pass", URL: "https://music.home.lan", User: "nick",
			Fields: []string{"salt", "token"},
		},
		{
			ID: 5, Kind: accounts.KindJellyfin, Name: "Jelly", URL: "https://jellyfin.home.lan", User: "nick",
			Fields: []string{"token"},
		},
	}

	_, ok := s.Update(s.Open()())
	require.True(t, ok)

	for key, want := range map[string]string{
		"subsonic:3": signin.MethodAPIKey, "subsonic:4": signin.MethodPassword, "jellyfin:5": "",
	} {
		assert.Equal(t, want, s.Server(key).Method, key)
	}
}
