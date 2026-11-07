// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/nicholas-fedor/gofi/internal/signin"

	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// signInRig returns a flow rig whose model lists a Plex, a Jellyfin and a Subsonic server, with
// the Subsonic server's address and user on its card, and fake sign-ins for each kind.
func signInRig(t *testing.T) (*flowRig, *designtest.Jellyfin, *designtest.Plex) {
	t.Helper()

	rig := newFlowRig(t, false)
	jellyfinAdder, plexLinker := rig.accts.Jellyfin, rig.accts.Plex

	for _, src := range []source.Connection{
		{Key: designtest.PlexKey, Name: "Plex", Kind: accounts.KindPlex, Status: source.StatusSignIn},
		{Key: designtest.JellyfinKey, Name: "Jellyfin", Kind: accounts.KindJellyfin, Status: source.StatusSignIn},
		{Key: designtest.ServerKey, Name: boardServerName, Kind: accounts.KindSubsonic, Status: source.StatusSignIn},
	} {
		rig.model.lineup.Add(&src)
	}

	rig.admin.Listed = []accounts.Account{designtest.SourcesAccounts()[1]}
	rig.send(t, rig.model.view.sources.Open()())

	return rig, jellyfinAdder, plexLinker
}

// TestOpenSignIn covers signing in to a server again by its kind. Link Plex opens for Plex and asks
// plex.tv for a code as it opens. Quick Connect opens for Jellyfin. The password opens for
// Subsonic, with the address and user filled in. The local files and a key no source has open
// nothing.
func TestOpenSignIn(t *testing.T) {
	t.Parallel()

	rig, _, plexLinker := signInRig(t)

	start := openFlow(t, rig.model, signInAsk(t, rig.model, designtest.PlexKey))
	require.NotNil(t, start, "Link Plex asks for a code as it opens")

	plexDlg, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)

	rig.model.Update(start())
	assert.Contains(t, drawnDialog(t, plexDlg), "Waiting for approval")
	assert.Equal(t, []string{"start"}, plexLinker.Calls)

	rig.send(t, signindialog.AgainMsg{Key: designtest.JellyfinKey})
	jellyfinDlg, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)
	assert.Contains(t, drawnDialog(t, jellyfinDlg), "Sign in to Jellyfin")

	rig.send(t, signindialog.AgainMsg{Key: designtest.ServerKey})
	subsonicDlg, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)
	shown := drawnDialog(t, subsonicDlg)
	assert.Contains(t, shown, "Sign in to "+boardServerName)
	assert.Contains(t, shown, "nick", "the user is filled in")
	assert.Equal(t, subsonicDlg.Control(signin.FieldPassword), subsonicDlg.Focus())

	rig.model.closeDialog()
	rig.send(t, signindialog.AgainMsg{Key: source.LocalKey})
	assert.Nil(t, rig.model.view.dialog)

	rig.send(t, signindialog.AgainMsg{Key: "nowhere:1"})
	assert.Nil(t, rig.model.view.dialog)
}

// TestOpenFlowsWithout covers a model with nothing to sign in with opening no sign-in dialog.
func TestOpenFlowsWithout(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)
	rig.model.opts.SignIn = nil

	for _, key := range []string{designtest.PlexKey, designtest.JellyfinKey, designtest.ServerKey} {
		assert.Nil(t, openFlow(t, rig.model, signInAsk(t, rig.model, key)))
	}

	assert.Nil(t, rig.model.view.dialog)
}

// TestRelinkedServer covers a server signed in to again taking its old connection's place in the
// sources. It is tested at once and listed again while it is active. A failed sign-in is logged.
// The new connection carries an error, so its listing fails without a server. The commands are not
// run, since the toasts of the servers that need signing in wait on timers.
func TestRelinkedServer(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)
	require.True(t, rig.model.lineup.Activate(designtest.PlexKey))

	conn := designtest.Served(t, &accounts.Account{ID: 4, Name: "Plex", Kind: accounts.KindPlex}, nil, errFake)

	_, cmd := rig.model.Update(signindialog.ServerAddedMsg{Err: nil, Conn: conn, Owner: nil, Albums: signindialog.NoCount, Gen: 0, Relinked: true})
	assert.NotNil(t, cmd, "the active source is listed again")

	src, ok := rig.model.lineup.ByKey(designtest.PlexKey)
	require.True(t, ok)
	assert.Equal(t, source.StatusOffline, src.Status, "the new connection replaces the old one")

	active, _ := rig.model.lineup.Active()
	assert.Equal(t, designtest.PlexKey, active.Key)
	assert.Equal(t, style.GlyphLoading, cardBadge(t, rig.model.view.sources, designtest.PlexKey).Mark,
		"the card tests the server at once")

	rig.model.Update(signindialog.ServerAddedMsg{Err: errFake, Conn: conn, Owner: nil, Albums: signindialog.NoCount, Gen: 0, Relinked: true})
	assert.Contains(t, rig.log.String(), "could not sign in to the server")
}

// TestAddedServerTested covers a server added through a flow being tested at once, so its card
// shows whether it works rather than that it was not checked.
func TestAddedServerTested(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)
	conn := designtest.Served(t, &accounts.Account{ID: 8, Name: "Jellyfin", Kind: accounts.KindJellyfin}, nil, errFake)

	_, cmd := rig.model.Update(signindialog.ServerAddedMsg{Err: nil, Conn: conn, Owner: nil, Albums: signindialog.NoCount, Gen: 0, Relinked: false})
	assert.NotNil(t, cmd)
	assert.Equal(t, style.GlyphLoading, cardBadge(t, rig.model.view.sources, conn.Key).Mark)
}

// TestYouTubeSignInFlow covers Sign in on a YouTube card of a Google account. The sign-in opens
// once the secrets store is open and asks Google for a code with the source's client. The approved
// sign-in puts the source built anew in the old one's place and tests it.
func TestYouTubeSignInFlow(t *testing.T) {
	t.Parallel()

	rig, adder := youtubeRig(t)
	// The source is connected, so no sign-in toast waits out its timer in the drain.
	first := &designtest.TestedServer{Err: nil, Tests: 0}
	old := source.Connection{
		Key: boardYouTubeKey, Name: youtubekind.Name, Kind: accounts.KindYouTube, Status: source.StatusConnected, InSearch: true,
		Searcher: first, Test: first.Test,
	}
	rig.model.lineup.Add(&old)

	renewed := &designtest.TestedServer{Err: nil, Tests: 0}
	adder.Source = source.Connection{
		Key: boardYouTubeKey, Name: youtubekind.Name, Kind: accounts.KindYouTube, Status: source.StatusUnchecked,
		InSearch: true, Searcher: renewed, Test: renewed.Test,
	}

	cmd := openFlow(t, rig.model, signindialog.AgainMsg{Key: boardYouTubeKey})

	again, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok, "Sign in opens the Google sign-in in the account dialog")
	assert.Contains(t, drawnDialog(t, again), "Sign in to YouTube")

	drain(t, rig.model, cmd)

	assert.Nil(t, rig.model.view.dialog, "the sign-in closed the dialog")

	src, ok := rig.model.lineup.ByKey(boardYouTubeKey)
	require.True(t, ok)
	assert.Same(t, renewed, src.Searcher, "the source built anew took the old one's place")
	assert.Equal(t, 1, renewed.Tests)
	assert.Equal(t, "again "+boardYouTubeKey+"\nrelink "+boardYouTubeKey, adder.Called())
}
