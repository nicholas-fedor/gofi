// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"testing"

	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"

	plexdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/plex"

	jellyfindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/jellyfin"

	subsonicdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/roster"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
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
	rig.model.opts.Jellyfin, rig.model.opts.Plex = designtest.NewJellyfin(t), designtest.NewPlex(t)
	rig.model.opts.YouTube = newFakeYouTube(t)

	for _, src := range []roster.Source{
		{Key: designtest.JellyfinKey, Name: "Jellyfin", Kind: accounts.KindJellyfin, Status: accounts.StatusConnected},
		{Key: designtest.PlexKey, Name: "Plex", Kind: accounts.KindPlex, Status: accounts.StatusConnected},
		{Key: boardYouTubeKey, Name: youtube.Name, Kind: accounts.KindYouTube, Status: accounts.StatusConnected},
	} {
		rig.model.lineup.add(src)
	}

	return rig
}

// TestOpenEdit covers what Edit opens for each source: the Settings view's Library section for
// the local files, and the Edit dialog of each kind, through the message the cards send. A key
// the sources do not hold opens nothing, and so does a server without an editor.
func TestOpenEdit(t *testing.T) {
	t.Parallel()

	rig := editRig(t)

	rig.send(t, sourcesview.EditAskMsg{Key: sources.LocalKey})
	require.NotNil(t, rig.model.view.settings)
	assert.Equal(t, "Library", rig.model.view.settings.Crumb())

	_, used := rig.model.view.settings.Key(keymap.Esc)
	assert.True(t, used, "the section's controls have focus, so esc goes back to the section list")

	rig.model.closeSettings()

	tests := []struct {
		want any
		key  string
	}{
		{key: "zed:9", want: &subsonicdialog.EditDialog{}},
		{key: designtest.JellyfinKey, want: &jellyfindialog.Dialog{}},
		{key: designtest.PlexKey, want: &plexdialog.EditDialog{}},
		{key: boardYouTubeKey, want: &youtubedialog.Dialog[roster.Source]{}},
	}

	for _, tt := range tests {
		rig.send(t, sourcesview.EditAskMsg{Key: tt.key})
		assert.IsType(t, tt.want, rig.model.view.dialog, tt.key)
		rig.model.closeDialog()
	}

	rig.send(t, sourcesview.EditAskMsg{Key: "nowhere:1"})
	assert.Nil(t, rig.model.view.dialog)
	assert.Nil(t, rig.model.openEditFlow("nowhere:1"))

	rig.model.opts.Subsonic = nil
	rig.send(t, sourcesview.EditAskMsg{Key: "zed:9"})
	assert.Nil(t, rig.model.view.dialog, "no editor, no edit")

	assert.NotNil(t, rig.model.openEditFlow(boardYouTubeKey), "the dialog checks yt-dlp as it opens")
	assert.IsType(t, &youtubedialog.Dialog[roster.Source]{}, rig.model.view.dialog, "the YouTube edit needs no server editor")
	rig.model.closeDialog()
}

// TestLandEdit covers a saved edit taking the old source's place among the sources by its new
// name, which the sidebar then names, with the Sources view's cursor on its card, and a failed
// edit, which is logged and changes nothing.
func TestLandEdit(t *testing.T) {
	t.Parallel()

	rig := editRig(t)
	rig.send(t, tabPress(tabSources))
	rig.model.view.sources.Click(sourcesview.CardZone{Index: 1})

	rig.send(t, signin.SourceEditedMsg{Err: errors.New("refused"), Owner: nil, Conn: accounts.Connection{}, Gen: 0})
	assert.Contains(t, rig.log.String(), "could not edit the source")

	conn := accounts.Connection{Server: nil, Err: nil, Acct: accounts.Account{
		ID: 5, Kind: accounts.KindYouTube, Name: "Aardvark", Server: "youtube", InSearch: true,
	}}

	rig.model.view.sources.Click(sourcesview.CardZone{Index: 3})
	rig.send(t, signin.SourceEditedMsg{Err: nil, Owner: nil, Conn: conn, Gen: 0})

	src, ok := rig.model.lineup.byKey(boardYouTubeKey)
	require.True(t, ok)
	assert.Equal(t, "Aardvark", src.Name)
	assert.Equal(t, 1, rig.model.view.sources.Cursor(), "the cursor follows the renamed card")
	assert.Contains(t, rig.model.View().Content, "Aardvark")
}
