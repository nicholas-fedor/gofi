// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// Settings, copy and layout of the Library section, from its board.
const (
	// musicFoldersHintCopy follows the music folders.
	musicFoldersHintCopy = "Folders gofi scans for music."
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

// AddFolder adds a folder to the music folders, as the Add folder dialog keeps it.
//
// Parameters:
//   - root: the folder.
//
// Returns:
//   - tea.Cmd: the write, or nil while one is in flight or there is no store.
func (s *State) AddFolder(root string) tea.Cmd {
	return s.write(settings.LocalPathsKey, append(s.values.folders(), root)...)
}

// RemoveFolder removes a folder from the music folders, as the dialog that asks before it does.
//
// Parameters:
//   - folder: the folder.
//
// Returns:
//   - tea.Cmd: the write, or nil while one is in flight or there is no store.
func (s *State) RemoveFolder(folder string) tea.Cmd {
	return s.write(settings.LocalPathsKey, withoutFolder(s.values.folders(), folder)...)
}

// folderStatus says how a music folder is kept current, as the watch last reported it. The
// folder is watched, checked every so many minutes, or missing. The status is empty while the
// watch has not reported the folder or watching is off.
//
// Parameters:
//   - folder: the music folder.
//
// Returns:
//   - string: the status, or "".
func (s *State) folderStatus(folder string) string {
	sources := s.deps.Sources
	if sources == nil || !s.values.on(settings.LocalWatchKey) {
		return ""
	}

	local := sources.Local()

	at := slices.IndexFunc(local.Folders, func(each source.WatchedFolder) bool { return each.Root == folder })
	if at < 0 {
		return ""
	}

	switch local.Folders[at].State {
	case source.FolderWatched:
		return sourcecard.WatchingCopy
	case source.FolderPolled:
		return sourcecard.Polling(max(local.Poll, 1))
	case source.FolderMissing:
		return sourcecard.MissingFolderCopy
	default:
		return ""
	}
}

// libraryLines returns the lines of the Library section. The music folders come first, each with
// how it is kept current, and the cursor's row has a Remove button. Then come the watch, the
// checks of the folders gofi cannot watch, and whether a search asks the folders.
//
// Returns:
//   - []paneLine: the lines.
func (s *State) libraryLines() []paneLine {
	pane := newPaneRows(sectionNames()[SectionLibrary], "", nil)

	pane.add(caption.FoldersLabel, musicFoldersHintCopy, buttonsValue(addFolderButtonCopy, rescanCopy),
		pressAct(func(button int) tea.Cmd {
			switch button {
			case addFolderButton:
				return view.Ask(view.AddFolderMsg{Keep: s.AddFolder})
			case rescanButton:
				return action(ActionRescan)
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
			others := slices.ContainsFunc(folders, func(each string) bool { return each != folder })

			return view.Ask(view.RemoveFolderMsg{
				Remove: func() tea.Cmd { return s.RemoveFolder(folder) }, Folder: folder, Others: others,
			})
		}))
	}

	pane.rule()
	pane.blank()
	pane.toggle(watchCopy, watchHintCopy, settings.LocalWatchKey, s.values)

	lo, hi := s.values.bounds(settings.LocalPollKey)
	pane.add(pollCopy, pollHintCopy+rangeFromCopy+strconv.Itoa(int(lo))+rangeToCopy+strconv.Itoa(int(hi))+
		sourcecard.MinutesUnit+rangeEndCopy,
		stepperValue(strconv.Itoa(int(s.values.number(settings.LocalPollKey)))+sourcecard.MinutesUnit),
		stepAct(settings.LocalPollKey, pollStep, lo, hi))
	pane.group()
	pane.toggle(includeCopy, includeHintCopy, settings.SearchLocalKey, s.values)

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
