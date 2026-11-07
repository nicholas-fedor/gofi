// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// TestLibraryLines covers the Library section. The buttons ask the caller for the Add folder
// dialog and a rescan. Each music folder shows how it is kept current, with a Remove that asks
// the caller about the folder, saying whether other folders stay. Then come the watch's toggle, the checks' stepper with its range
// from the setting, and the search's toggle.
func TestLibraryLines(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-library-120x36")
	lines := state.libraryLines()
	music := filepath.Join(xdg.Home, "Music")

	assert.Equal(t, []string{caption.FoldersLabel, "~/Music", settingstest.BoardNASFolder, watchCopy, pollCopy, includeCopy}, labels(lines))
	added, ok := lines[2].act.press(addFolderButton)().(panel.AddFolderMsg)
	require.True(t, ok)
	assert.NotNil(t, added.Keep)
	assert.Equal(t, ActionMsg{Act: ActionRescan}, lines[2].act.press(rescanButton)())
	assert.Nil(t, lines[2].act.press(2))
	removed, ok := lines[6].act.press(0)().(panel.RemoveFolderMsg)
	require.True(t, ok)
	assert.Equal(t, music, removed.Folder)
	assert.True(t, removed.Others, "the NAS folder stays to rescan")
	assert.NotNil(t, removed.Remove)
	assert.Equal(t, "15 min", lines[13].value.text)
	assert.Equal(t, "Folders gofi cannot watch, such as shares, from 1 to 1440 min.", lines[14].label)
}

// TestLibraryNoFolders covers a library with no music folder: its list says so, and the cursor
// skips the line.
func TestLibraryNoFolders(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-library-120x36")
	state.write(settings.LocalPathsKey)

	lines := state.libraryLines()
	assert.Equal(t, noFoldersCopy, lines[6].label)
	assert.Nil(t, lines[6].act)
	assert.Equal(t, []string{caption.FoldersLabel, watchCopy, pollCopy, includeCopy}, labels(lines))
}

// TestFolderStatus covers how a music folder reads. It reads watched, checked every so many
// minutes, or missing. It reads nothing while the watch has not reported it. It reads nothing at
// all while watching is off or there is no Sources view to read.
func TestFolderStatus(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-library-120x36")
	view := boardLive(t, state)
	music := filepath.Join(xdg.Home, "Music")
	local := view.Local()
	rewatch := func(nas source.FolderState, poll time.Duration) {
		local.Folders[1].State = nas
		view.Watch(&source.WatchStatus{Folders: local.Folders, PollEvery: poll, Watching: false, Missing: false})
	}

	assert.Equal(t, sourcecard.WatchingCopy, state.folderStatus(music))
	assert.Equal(t, "checking every 15 min", state.folderStatus(settingstest.BoardNASFolder))
	assert.Empty(t, state.folderStatus("/elsewhere"), "a folder the watch has not reported")

	rewatch(source.FolderMissing, 15*time.Minute)
	assert.Equal(t, sourcecard.MissingFolderCopy, state.folderStatus(settingstest.BoardNASFolder))

	rewatch(source.FolderState(0), 15*time.Minute)
	assert.Empty(t, state.folderStatus(settingstest.BoardNASFolder))

	rewatch(source.FolderPolled, 0)
	assert.Equal(t, "checking every 1 min", state.folderStatus(settingstest.BoardNASFolder), "at least a minute")

	state.write(settings.LocalWatchKey, textFalse)
	assert.Empty(t, state.folderStatus(music), "watching is off")

	state.deps.Sources = nil
	assert.Empty(t, state.folderStatus(music))
}

// TestWithoutFolder covers leaving one folder out of the music folders, in their order, without
// changing the list it was given.
func TestWithoutFolder(t *testing.T) {
	t.Parallel()

	folders := []string{"/a", "/b", "/c"}

	assert.Equal(t, []string{"/a", "/c"}, withoutFolder(folders, "/b"))
	assert.Equal(t, []string{"/a", "/b", "/c"}, folders)
	assert.Equal(t, folders, withoutFolder(folders, "/d"))
}

// TestFolderWrites covers a folder added at the end of the music folders and one removed, each
// written to the store.
func TestFolderWrites(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-library-120x36")
	music := filepath.Join(xdg.Home, "Music")

	rig.land(t, rig.state.AddFolder("/srv/music"))
	assert.Equal(t, []string{music, settingstest.BoardNASFolder, "/srv/music"}, rig.state.Folders())

	rig.land(t, rig.state.RemoveFolder(settingstest.BoardNASFolder))
	assert.Equal(t, []string{music, "/srv/music"}, rig.state.Folders())
	assert.Len(t, rig.store.Writes(), 2)
}
