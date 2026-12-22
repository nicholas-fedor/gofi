// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// watched is a Sources view that reports the local files as the test sets them.
type watched struct {
	// local is what the local files are doing.
	local sourcecard.LocalActivity
}

// watched implements [Activity].
var _ Activity = (*watched)(nil)

// Local returns what the local files are doing.
//
// Returns:
//   - sourcecard.LocalActivity: the activity.
func (w *watched) Local() sourcecard.LocalActivity {
	return w.local
}

// boardSection returns the Library section the Library board shows, with ~/Music watched and the
// NAS folder checked every 15 minutes.
//
// Returns:
//   - *State: the section.
//   - *settingstest.Host: the host it reads and writes through.
//   - *watched: the local files' activity.
func boardSection() (*State, *settingstest.Host, *watched) {
	host := settingstest.NewHost()
	sources := &watched{local: sourcecard.LocalActivity{
		Folders: []source.WatchedFolder{
			{Root: filepath.Join(xdg.Home, "Music"), State: source.FolderWatched},
			{Root: settingstest.BoardNASFolder, State: source.FolderPolled},
		},
		Percent: 0, Poll: 15, Scanning: false, Watching: false, Missing: false,
	}}

	return New(host, sources), host, sources
}

// TestLibraryLines covers the Library section.
//
// The buttons request the Add folder dialog and a rescan from the caller, and each music folder
// shows how it is kept current. Its Remove button requests the question about the folder from the
// caller, and says whether other folders are left.
//
// Then come the watch's toggle, the checks' stepper with its range from the setting, the search's
// toggle, and the Sort without picker.
func TestLibraryLines(t *testing.T) {
	t.Parallel()

	state, _, _ := boardSection()
	lines := state.Lines("Library")
	music := filepath.Join(xdg.Home, "Music")

	assert.Equal(t, []string{
		caption.FoldersLabel, filepath.FromSlash("~/Music"), settingstest.BoardNASFolder, watchCopy, pollCopy, includeCopy, articlesCopy,
	}, settingstest.Labels(lines))
	added, ok := lines[2].Act.Press(addFolderButton)().(ask.AddFolderMsg)
	require.True(t, ok)
	assert.NotNil(t, added.Keep)
	assert.Equal(t, pane.ActionMsg{Act: pane.ActionRescan}, lines[2].Act.Press(rescanButton)())
	assert.Nil(t, lines[2].Act.Press(2))
	removed, ok := lines[6].Act.Press(0)().(ask.RemoveFolderMsg)
	require.True(t, ok)
	assert.Equal(t, music, removed.Folder)
	assert.True(t, removed.Others, "the NAS folder stays to rescan")
	assert.NotNil(t, removed.Remove)
	assert.Equal(t, sourcecard.WatchingCopy, lines[6].Cells[0].Text)
	assert.Equal(t, "15 min", lines[13].Value.Text)
	assert.Equal(t, "Folders gofi cannot watch, such as shares, from 1 to 1440 min.", lines[14].Label)
}

// TestLibraryNoFolders covers a library with no music folder, which its list says and whose line
// the cursor skips.
func TestLibraryNoFolders(t *testing.T) {
	t.Parallel()

	state, host, _ := boardSection()
	host.Write(settings.LocalPathsKey)

	lines := state.Lines("Library")
	assert.Equal(t, noFoldersCopy, lines[6].Label)
	assert.Nil(t, lines[6].Act)
	assert.Equal(t, []string{caption.FoldersLabel, watchCopy, pollCopy, includeCopy, articlesCopy},
		settingstest.Labels(lines))
}

// TestFolderStatus covers how a music folder reads, which is watched, checked every so many
// minutes, or missing. It reads nothing while the watch has not reported it, while watching is off,
// or without a Sources view to read.
func TestFolderStatus(t *testing.T) {
	t.Parallel()

	state, host, sources := boardSection()
	music := filepath.Join(xdg.Home, "Music")
	rewatch := func(nas source.FolderState, poll int) {
		sources.local.Folders[1].State, sources.local.Poll = nas, poll
	}

	assert.Equal(t, sourcecard.WatchingCopy, state.folderStatus(music))
	assert.Equal(t, "checking every 15 min", state.folderStatus(settingstest.BoardNASFolder))
	assert.Empty(t, state.folderStatus("/elsewhere"), "a folder the watch has not reported")

	rewatch(source.FolderMissing, 15)
	assert.Equal(t, sourcecard.MissingFolderCopy, state.folderStatus(settingstest.BoardNASFolder))

	rewatch(source.FolderState(0), 15)
	assert.Empty(t, state.folderStatus(settingstest.BoardNASFolder))

	rewatch(source.FolderPolled, 0)
	assert.Equal(t, "checking every 1 min", state.folderStatus(settingstest.BoardNASFolder), "at least a minute")

	host.Write(settings.LocalWatchKey, settings.TextFalse)
	assert.Empty(t, state.folderStatus(music), "watching is off")

	host.Write(settings.LocalWatchKey, settings.TextTrue)
	state.sources = nil
	assert.Empty(t, state.folderStatus(music))
}

// TestFolderWrites covers a folder added at the end of the music folders and one removed, both
// written through the Settings view.
func TestFolderWrites(t *testing.T) {
	t.Parallel()

	state, host, _ := boardSection()
	music := filepath.Join(xdg.Home, "Music")

	// A write makes the paths absolute, which start with a drive on Windows.
	nas, err := filepath.Abs(settingstest.BoardNASFolder)
	require.NoError(t, err)

	added, err := filepath.Abs("/srv/music")
	require.NoError(t, err)

	assert.Nil(t, state.addFolder(added))
	assert.Equal(t, []string{music, nas, added}, host.Values().Folders())

	assert.Nil(t, state.removeFolder(nas))
	assert.Equal(t, []string{music, added}, host.Values().Folders())
	assert.Len(t, host.Writes(), 2)
}
