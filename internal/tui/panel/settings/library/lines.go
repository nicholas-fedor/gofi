// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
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
	// includeCopy labels whether a search includes the music folders.
	includeCopy = "Include in search"
	// includeHintCopy follows whether a search includes the music folders.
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

// addFolder adds a folder to the music folders, as the Add folder dialog keeps it.
//
// Parameters:
//   - root: the folder.
//
// Returns:
//   - tea.Cmd: the write, or nil while one is in flight or there is no store.
func (s *State) addFolder(root string) tea.Cmd {
	return s.host.Write(settings.LocalPathsKey, append(s.host.Values().Folders(), root)...)
}

// removeFolder removes a folder from the music folders, as the dialog that asks before it does.
//
// Parameters:
//   - folder: the folder.
//
// Returns:
//   - tea.Cmd: the write, or nil while one is in flight or there is no store.
func (s *State) removeFolder(folder string) tea.Cmd {
	return s.host.Write(settings.LocalPathsKey, settings.WithoutFolder(s.host.Values().Folders(), folder)...)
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
	sources := s.sources
	if sources == nil || !s.host.Values().On(settings.LocalWatchKey) {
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

// Lines returns the lines of the Library section.
//
// The music folders come first, each with how it is kept current, and the cursor's row has a Remove
// button. Then come the watch, the checks of the folders gofi cannot watch, whether a search
// includes the folders, and the words names sort without.
//
// Parameters:
//   - title: the section's title.
//
// Returns:
//   - []pane.Line: the lines.
func (s *State) Lines(title string) []pane.Line {
	rows := pane.NewRows(title, "", nil)
	values := s.host.Values()

	rows.Add(caption.FoldersLabel, musicFoldersHintCopy, pane.ButtonsValue(addFolderButtonCopy, rescanCopy),
		pane.PressAct(func(button int) tea.Cmd {
			switch button {
			case addFolderButton:
				return ask.Ask(ask.AddFolderMsg{Keep: s.addFolder})
			case rescanButton:
				return ask.Ask(pane.ActionMsg{Act: pane.ActionRescan})
			default:
				return nil
			}
		}))
	rows.Rule()

	folders := values.Folders()
	if len(folders) == 0 {
		rows.Item(noFoldersCopy, nil, pane.NoValue(), nil)
	}

	for _, folder := range folders {
		rows.Item(format.HomePath(folder), []pane.Cell{
			{Text: s.folderStatus(folder), At: folderStatusInset, Tone: theme.TextMuted},
		}, pane.CursorButtonValue(box.RemoveCopy), pane.PressAct(func(int) tea.Cmd {
			others := slices.ContainsFunc(folders, func(each string) bool { return each != folder })

			return ask.Ask(ask.RemoveFolderMsg{
				Remove: func() tea.Cmd { return s.removeFolder(folder) }, Folder: folder, Others: others,
			})
		}))
	}

	rows.Rule()
	rows.Blank()
	rows.Toggle(watchCopy, watchHintCopy, settings.LocalWatchKey, values)

	lo, hi := values.Bounds(settings.LocalPollKey)
	rows.Add(pollCopy, pollHintCopy+pane.RangeFromCopy+strconv.Itoa(int(lo))+pane.RangeToCopy+strconv.Itoa(int(hi))+
		sourcecard.MinutesUnit+pane.RangeEndCopy,
		pane.StepperValue(strconv.Itoa(int(values.Number(settings.LocalPollKey)))+sourcecard.MinutesUnit),
		pane.StepAct(settings.LocalPollKey, pollStep, lo, hi))
	rows.Group()
	rows.Toggle(includeCopy, includeHintCopy, settings.SearchLocalKey, values)
	rows.Group()
	rows.Add(articlesCopy, articlesHintCopy, s.articlesValue(),
		pane.MenuAct(settings.LibraryArticlesKey, s.articlesMenu))

	return rows.Lines()
}
