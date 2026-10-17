// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// TestLibraryLines covers the Library section: the buttons that ask the model for the Add
// folder dialog and a rescan, each music folder with how it is kept current and a Remove that
// asks the model about the folder, and the watch's toggle, the checks' stepper with its range
// from the setting, and the search's toggle.
func TestLibraryLines(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-library-120x36")
	lines := state.libraryLines()
	music := filepath.Join(xdg.Home, "Music")

	assert.Equal(t, []string{foldersStep, "~/Music", boardNASFolder, watchCopy, pollCopy, includeCopy}, labels(lines))
	assert.Equal(t, settingsActionMsg{arg: "", act: actionAddFolder}, lines[2].act.press(addFolderButton)())
	assert.Equal(t, settingsActionMsg{arg: "", act: actionRescan}, lines[2].act.press(rescanButton)())
	assert.Nil(t, lines[2].act.press(2))
	assert.Equal(t, settingsActionMsg{arg: music, act: actionRemoveFolder}, lines[6].act.press(0)())
	assert.Equal(t, "15 min", lines[13].value.text)
	assert.Equal(t, "Folders gofi cannot watch, such as shares, from 1 to 1440 min.", lines[14].label)
}

// TestLibraryNoFolders covers a library with no music folder: its list says so, and the cursor
// skips the line.
func TestLibraryNoFolders(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-library-120x36")
	state.write(libraryPathsKey)

	lines := state.libraryLines()
	assert.Equal(t, noFoldersCopy, lines[6].label)
	assert.Nil(t, lines[6].act)
	assert.Equal(t, []string{foldersStep, watchCopy, pollCopy, includeCopy}, labels(lines))
}

// TestFolderStatus covers how a music folder reads: watched, checked every so many minutes,
// missing, nothing while the watch has not reported it, and nothing at all while watching is
// off or there is no Sources view to read.
func TestFolderStatus(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-library-120x36")
	music := filepath.Join(xdg.Home, "Music")
	local := state.live.sources.Local()
	rewatch := func(nas watch.FolderState, poll time.Duration) {
		local.Folders[1].State = nas
		state.live.sources.Watch(&watch.Status{Folders: local.Folders, PollEvery: poll, Watching: false, Missing: false})
	}

	assert.Equal(t, sourcesview.WatchingCopy, state.folderStatus(music))
	assert.Equal(t, "checking every 15 min", state.folderStatus(boardNASFolder))
	assert.Empty(t, state.folderStatus("/elsewhere"), "a folder the watch has not reported")

	rewatch(watch.FolderMissing, 15*time.Minute)
	assert.Equal(t, sourcesview.MissingFolderCopy, state.folderStatus(boardNASFolder))

	rewatch(watch.FolderState(0), 15*time.Minute)
	assert.Empty(t, state.folderStatus(boardNASFolder))

	rewatch(watch.FolderPolled, 0)
	assert.Equal(t, "checking every 1 min", state.folderStatus(boardNASFolder), "at least a minute")

	state.write(libraryWatchKey, textFalse)
	assert.Empty(t, state.folderStatus(music), "watching is off")

	state.live.sources = nil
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
