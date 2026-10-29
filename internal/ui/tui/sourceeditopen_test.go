// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"testing"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"

	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// editRig returns the flow rig with the Jellyfin and Plex servers and YouTube, and their sources
// after Zed.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *flowRig: the rig.
func editRig(t *testing.T) *flowRig {
	t.Helper()

	rig := newFlowRig(t, false)
	useYouTube(&rig.model.opts, rig.accts, newFakeYouTube(t))

	for _, src := range []source.Connection{
		{Key: designtest.JellyfinKey, Name: "Jellyfin", Kind: accounts.KindJellyfin, Status: source.StatusConnected},
		{Key: designtest.PlexKey, Name: "Plex", Kind: accounts.KindPlex, Status: source.StatusConnected},
		{Key: boardYouTubeKey, Name: youtubekind.Name, Kind: accounts.KindYouTube, Status: source.StatusConnected},
	} {
		rig.model.lineup.add(&src)
	}

	return rig
}

// TestOpenEdit covers what Edit opens for each source: the Settings view's Library section for
// the local files, and the Edit dialog of each kind, through the message the cards send. A key
// the sources do not hold opens nothing, and so does a server without an editor.
func TestOpenEdit(t *testing.T) {
	t.Parallel()

	rig := editRig(t)

	rig.send(t, sourcesview.EditAskMsg{Key: source.LocalKey})
	require.NotNil(t, rig.model.view.settings)
	assert.Equal(t, "Library", rig.model.view.settings.Crumb())

	_, used := rig.model.view.settings.Key(keymap.Esc)
	assert.True(t, used, "the section's controls have focus, so esc goes back to the section list")

	rig.model.closeSettings()

	tests := []struct {
		want any
		key  string
	}{
		{key: "zed:9", want: &accountdialog.Dialog{}},
		{key: designtest.JellyfinKey, want: &accountdialog.Dialog{}},
		{key: designtest.PlexKey, want: &accountdialog.Dialog{}},
		{key: boardYouTubeKey, want: &accountdialog.Dialog{}},
	}

	for _, tt := range tests {
		rig.send(t, sourcesview.EditAskMsg{Key: tt.key})
		assert.IsType(t, tt.want, rig.model.view.dialog, tt.key)
		rig.model.closeDialog()
	}

	rig.send(t, sourcesview.EditAskMsg{Key: "nowhere:1"})
	assert.Nil(t, rig.model.view.dialog)
	assert.Nil(t, rig.model.openEditFlow("nowhere:1"))

	rig.model.opts.SignIn = nil
	rig.send(t, sourcesview.EditAskMsg{Key: "zed:9"})
	assert.Nil(t, rig.model.view.dialog, "no editor, no edit")
	assert.Nil(t, rig.model.openEditFlow(boardYouTubeKey), "YouTube edits through the same accounts")
}

// TestLandEdit covers a saved edit taking the old source's place among the sources by its new
// name, which the sidebar then names, with the Sources view's cursor on its card, and a failed
// edit, which is logged and changes nothing.
func TestLandEdit(t *testing.T) {
	t.Parallel()

	rig := editRig(t)
	rig.send(t, tabPress(tabSources))
	rig.model.view.sources.Click(sourcesview.CardZone{Index: 1})

	rig.send(t, signin.SourceEditedMsg{Err: errors.New("refused"), Owner: nil, Conn: source.Connection{}, Gen: 0})
	assert.Contains(t, rig.log.String(), "could not edit the source")

	conn := designtest.ServerConn(accounts.KindYouTube+":5", "Aardvark", accounts.KindYouTube)

	rig.model.view.sources.Click(sourcesview.CardZone{Index: 3})
	rig.send(t, signin.SourceEditedMsg{Err: nil, Owner: nil, Conn: conn, Gen: 0})

	src, ok := rig.model.lineup.byKey(boardYouTubeKey)
	require.True(t, ok)
	assert.Equal(t, "Aardvark", src.Name)
	assert.Equal(t, 1, rig.model.view.sources.Cursor(), "the cursor follows the renamed card")
	assert.Contains(t, rig.model.View().Content, "Aardvark")
}

// TestOpenYouTubeEdit covers the model opening the Edit YouTube dialog of a source with how its
// card says it signs in, and opening nothing without a YouTube adder.
func TestOpenYouTubeEdit(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	src := source.Connection{Key: boardYouTubeKey, Name: youtubekind.Name, Kind: accounts.KindYouTube}

	rig.model.lineup.add(&src)

	assert.Nil(t, rig.model.openEdit(src.Key))
	assert.Nil(t, rig.model.view.dialog)

	useYouTube(&rig.model.opts, rig.accts, newFakeYouTube(t))
	landCookiesLogin(t, rig)

	assert.NotNil(t, rig.model.openEdit(src.Key), "the edit opens at once, without the secrets store")

	d, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)
	assert.Contains(t, drawnDialog(t, d), "Edit YouTube")
	assert.Equal(t, youtubekind.ModeCookies, youTubeMode(t, d))

	rig.model.closeDialog()
}
