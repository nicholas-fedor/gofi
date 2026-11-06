// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/confirm"
	folderdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/folder"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// Copy of the dialog that asks before a music folder is removed, in the voice of the flow
// dialogs.
const (
	// removeFolderCopy is the dialog's first line.
	removeFolderCopy = "gofi stops scanning this folder."
	// droppedTracksCopy says the removed folder's tracks leave the library, as the rescan of the
	// other folders drops them.
	droppedTracksCopy = "Its tracks leave the library."
	// keptTracksCopy says the tracks stay, as no folder is left to rescan.
	keptTracksCopy = "Its tracks stay in the library."
)

// folderAsk opens the dialog of a music folder the Settings view asks for: the one that adds a
// folder, or the one that asks before a folder is removed.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, as opening starts no command.
//   - bool: whether the message was such an ask.
func (m *Model) folderAsk(msg tea.Msg) (tea.Cmd, bool) {
	asked, ok := msg.(settingsview.ActionMsg)
	if !ok {
		return nil, false
	}

	switch asked.Act {
	case settingsview.ActionAddFolder:
		m.openFolderDialog()
	case settingsview.ActionRemoveFolder:
		m.openRemoveFolder(asked.Arg)
	default:
		return nil, false
	}

	return nil, true
}

// openFolderDialog opens the Add folder dialog over the Settings view, which adds the folder to
// the music folders it shows once the music folders setting finds it there.
func (m *Model) openFolderDialog() {
	state := m.view.settings
	if state == nil {
		return
	}

	m.openDialog(folderdialog.New(folderdialog.Deps{
		Check: settings.ExpandFolder,
		Keep:  state.AddFolder,
		Run:   m.run,
	}))
}

// openRemoveFolder opens the dialog that asks before a music folder is removed, which then
// leaves the music folders the Settings view shows. Its tracks leave the library with it once
// the watch rescans the folders.
//
// Parameters:
//   - folder: the folder.
func (m *Model) openRemoveFolder(folder string) {
	state := m.view.settings
	if state == nil {
		return
	}

	note := keptTracksCopy
	if slices.ContainsFunc(state.Folders(), func(each string) bool { return each != folder }) {
		note = droppedTracksCopy
	}

	title := dialog.RemoveCopy + " " + format.HomePath(folder)

	m.openDialog(confirmdialog.New(title, dialog.RemoveCopy, []confirmdialog.Line{
		{Text: removeFolderCopy, Tone: theme.TextMuted}, {Text: note, Tone: theme.TextDim},
	}, func() tea.Cmd {
		return state.RemoveFolder(folder)
	}))
}
