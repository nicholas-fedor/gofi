// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// Settings, copy and layout of the Library section, from its board.
const (
	// libraryWatchKey is whether the running gofi watches the music folders.
	libraryWatchKey = "library.watch"
	// pollMinutesKey is the minutes between checks of a folder gofi cannot watch.
	pollMinutesKey = "library.poll_minutes"
	// musicFoldersHintCopy follows the music folders.
	musicFoldersHintCopy = "Folders gofi scans for music."
	// foldersStep labels the music folders.
	foldersStep = "Music folders"
	// addFolderButtonCopy is the button that opens the Add folder dialog.
	addFolderButtonCopy = "Add folder…"
	// rescanCopy is the button that scans the music folders.
	rescanCopy = "Rescan now"
	// noFoldersCopy stands in the list while there is no music folder.
	noFoldersCopy = "No music folders yet"
	// watchCopy labels the watch of the folders.
	watchCopy = "Watch for changes"
	// watchHintCopy follows the watch of the folders.
	watchHintCopy = "New and changed files show up without a rescan."
	// pollCopy labels the checks of the folders gofi cannot watch.
	pollCopy = "Check every"
	// pollHintCopy starts the line below the checks, before their range.
	pollHintCopy = "Folders gofi cannot watch, such as shares, "
	// includeCopy labels whether a search asks the music folders.
	includeCopy = "Include in search"
	// includeHintCopy follows whether a search asks the music folders.
	includeHintCopy = "A search of every source asks the music folders."
	// folderStatusInset is where a folder's status starts in the pane.
	folderStatusInset = 35
	// pollStep is how far one press of the checks' stepper moves them, in minutes.
	pollStep = 1
)

// Buttons of the Music folders row, from left to right.
const (
	// addFolderButton adds a music folder.
	addFolderButton = iota
	// rescanButton scans the music folders.
	rescanButton
)

// folderStatus says how a music folder is kept current, as the watch last reported it:
// watched, checked every so many minutes, or missing, or nothing while the watch has not
// reported it, or watching is off.
//
// Parameters:
//   - folder: the music folder.
//
// Returns:
//   - string: the status, or "".
func (s *settingsState) folderStatus(folder string) string {
	view := s.live.sources
	if view == nil || !s.values.on(libraryWatchKey) {
		return ""
	}

	local := view.Local()

	at := slices.IndexFunc(local.Folders, func(each watch.Folder) bool { return each.Root == folder })
	if at < 0 {
		return ""
	}

	switch local.Folders[at].State {
	case watch.FolderWatched:
		return sourcesview.WatchingCopy
	case watch.FolderPolled:
		return sourcesview.Polling(max(local.Poll, 1))
	case watch.FolderMissing:
		return sourcesview.MissingFolderCopy
	default:
		return ""
	}
}

// libraryLines returns the lines of the Library section: the music folders, each with how it
// is kept current and a Remove button on the cursor's row, then the watch, the checks of the
// folders gofi cannot watch, and whether a search asks the folders.
//
// Returns:
//   - []paneLine: the lines.
func (s *settingsState) libraryLines() []paneLine {
	pane := newPaneRows(settingsSections()[sectionLibrary], "", nil)

	pane.add(foldersStep, musicFoldersHintCopy, buttonsValue(addFolderButtonCopy, rescanCopy),
		pressAct(func(button int) tea.Cmd {
			switch button {
			case addFolderButton:
				return settingsAction(actionAddFolder, "")
			case rescanButton:
				return settingsAction(actionRescan, "")
			default:
				return nil
			}
		}))
	pane.rule()

	folders := s.values.folders()
	if len(folders) == 0 {
		pane.item(noFoldersCopy, nil, noValue(), nil)
	}

	for _, folder := range folders {
		pane.item(format.HomePath(folder), []paneCell{
			{text: s.folderStatus(folder), at: folderStatusInset, tone: theme.TextMuted},
		}, cursorButtonValue(dialog.RemoveCopy), pressAct(func(int) tea.Cmd {
			return settingsAction(actionRemoveFolder, folder)
		}))
	}

	pane.rule()
	pane.blank()
	pane.toggle(watchCopy, watchHintCopy, libraryWatchKey, s.values)

	lo, hi := s.values.bounds(pollMinutesKey)
	pane.add(pollCopy, pollHintCopy+rangeFromCopy+strconv.Itoa(int(lo))+rangeToCopy+strconv.Itoa(int(hi))+
		sourcesview.MinutesUnit+rangeEndCopy,
		stepperValue(strconv.Itoa(int(s.values.number(pollMinutesKey)))+sourcesview.MinutesUnit),
		stepAct(pollMinutesKey, pollStep, lo, hi))
	pane.group()
	pane.toggle(includeCopy, includeHintCopy, searchLocalKey, s.values)

	return pane.lines
}

// withoutFolder returns the music folders without one of them.
//
// Parameters:
//   - folders: the music folders.
//   - folder: the folder to leave out.
//
// Returns:
//   - []string: the other folders, in their order.
func withoutFolder(folders []string, folder string) []string {
	return slices.DeleteFunc(slices.Clone(folders), func(each string) bool { return each == folder })
}

// cursorButtonValue returns one button that shows on the cursor's row alone.
//
// Parameters:
//   - label: the button's label.
//
// Returns:
//   - paneValue: the value.
func cursorButtonValue(label string) paneValue {
	value := buttonsValue(label)

	value.kind = valueCursorButton

	return value
}
