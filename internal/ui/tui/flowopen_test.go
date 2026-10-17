// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// signInRig returns a flow rig whose model lists a Plex, a Jellyfin and a Subsonic server, with
// the Subsonic server's address and user on its card, and fake sign-ins for each kind.
func signInRig(t *testing.T) (*flowRig, *fakeJellyfin, *fakePlex) {
	t.Helper()

	rig := newFlowRig(t, false)
	jellyfinAdder, plexLinker := newFakeJellyfin(t), newFakePlex(t)
	rig.model.opts.Jellyfin, rig.model.opts.Plex = jellyfinAdder, plexLinker

	for _, src := range []Source{
		{Key: boardPlexKey, Name: "Plex", Kind: accounts.KindPlex, Status: StatusSignIn},
		{Key: boardJellyfinKey, Name: "Jellyfin", Kind: accounts.KindJellyfin, Status: StatusSignIn},
		{Key: designtest.ServerKey, Name: boardServerName, Kind: accounts.KindSubsonic, Status: StatusSignIn},
	} {
		rig.model.lineup.add(src)
	}

	rig.model.view.sources.details.servers[designtest.ServerKey] = serverDetails{url: "https://music.home.lan", user: "nick"}

	return rig, jellyfinAdder, plexLinker
}

// TestOpenSignIn covers signing in to a server again by its kind: Link Plex for Plex, which asks
// plex.tv for a code as it opens, Quick Connect for Jellyfin, and the password for Subsonic,
// with the address and user filled in. The local files and a key no source has open nothing.
func TestOpenSignIn(t *testing.T) {
	t.Parallel()

	rig, _, plexLinker := signInRig(t)

	start := rig.model.openSignIn(boardPlexKey)
	require.NotNil(t, start, "Link Plex asks for a code as it opens")

	plexDlg, ok := rig.model.view.dialog.(*plexDialog)
	require.True(t, ok)
	assert.Equal(t, boardPlexKey, plexDlg.relink)

	rig.model.Update(start())
	assert.Equal(t, plexWaiting, plexDlg.phase)
	assert.Equal(t, []string{"start"}, plexLinker.calls)

	rig.send(t, signInMsg{key: boardJellyfinKey})
	jellyfinDlg, ok := rig.model.view.dialog.(*jellyfinDialog)
	require.True(t, ok)
	assert.Equal(t, boardJellyfinKey, jellyfinDlg.relink)

	rig.send(t, signInMsg{key: designtest.ServerKey})
	subsonicDlg, ok := rig.model.view.dialog.(*subsonicDialog)
	require.True(t, ok)
	assert.Equal(t, "Sign in to "+boardServerName, subsonicDlg.title)
	assert.Equal(t, "nick", subsonicDlg.user.Text())
	assert.Equal(t, subsonicPasswordControl, subsonicDlg.focus.At)

	rig.model.closeDialog()
	rig.send(t, signInMsg{key: sources.LocalKey})
	assert.Nil(t, rig.model.view.dialog)

	rig.send(t, signInMsg{key: "nowhere:1"})
	assert.Nil(t, rig.model.view.dialog)
}

// TestOpenFlowsWithout covers a model with nothing to sign in with opening no dialog.
func TestOpenFlowsWithout(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)
	rig.model.opts.Jellyfin, rig.model.opts.Plex, rig.model.opts.Adder = nil, nil, nil

	rig.model.openJellyfin()
	assert.Nil(t, rig.model.openPlex())

	for _, key := range []string{boardPlexKey, boardJellyfinKey, designtest.ServerKey} {
		assert.Nil(t, rig.model.openSignIn(key))
	}

	assert.Nil(t, rig.model.view.dialog)
}

// TestRelinkedServer covers a server signed in to again taking its old connection's place in
// the sources, tested at once and listed again while it is active, and a failed sign-in being
// logged. The new connection carries an error, so its listing fails without a server. The
// commands are not run, since the toasts of the servers that need signing in wait on timers.
func TestRelinkedServer(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)
	require.True(t, rig.model.lineup.activate(boardPlexKey))

	conn := plexConn()
	conn.Acct.ID, conn.Err = 4, errFake

	_, cmd := rig.model.Update(serverAddedMsg{err: nil, conn: conn, owner: nil, albums: noCount, gen: 0, relinked: true})
	assert.NotNil(t, cmd, "the active source is listed again")

	src, ok := rig.model.lineup.byKey(boardPlexKey)
	require.True(t, ok)
	assert.Equal(t, StatusOffline, src.Status, "the new connection replaces the old one")

	active, _ := rig.model.lineup.active()
	assert.Equal(t, boardPlexKey, active.Key)
	assert.Contains(t, rig.model.view.sources.testing, boardPlexKey, "the card tests the server at once")

	rig.model.Update(serverAddedMsg{err: errFake, conn: conn, owner: nil, albums: noCount, gen: 0, relinked: true})
	assert.Contains(t, rig.log.String(), "could not sign in to the server")
}

// TestAddedServerTested covers a server added through a flow being tested at once, so its card
// shows whether it works rather than that it was not checked.
func TestAddedServerTested(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)
	conn := jellyfinConn()
	conn.Acct.ID, conn.Err = 8, errFake

	_, cmd := rig.model.Update(serverAddedMsg{err: nil, conn: conn, owner: nil, albums: noCount, gen: 0, relinked: false})
	assert.NotNil(t, cmd)
	assert.Contains(t, rig.model.view.sources.testing, conn.Acct.Key())
}
