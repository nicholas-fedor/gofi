// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/confirm"
	folderdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/folder"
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

// openFolderDialog opens the Add folder dialog over the Settings view, which adds the folder to
// the music folders it shows once the music folders setting finds it there.
func (m *Model) openFolderDialog() {
	state := m.view.settings
	if state == nil {
		return
	}

	m.openDialog(folderdialog.New(folderdialog.Deps{
		Check: settings.ExpandFolder,
		Keep: func(root string) tea.Cmd {
			return state.write(libraryPathsKey, append(state.values.folders(), root)...)
		},
		Run: m.run,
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
	if len(withoutFolder(state.values.folders(), folder)) > 0 {
		note = droppedTracksCopy
	}

	title := dialog.RemoveCopy + " " + format.HomePath(folder)

	m.openDialog(confirmdialog.New(title, dialog.RemoveCopy, []confirmdialog.Line{
		{Text: removeFolderCopy, Tone: theme.TextMuted}, {Text: note, Tone: theme.TextDim},
	}, func() tea.Cmd {
		return state.write(libraryPathsKey, withoutFolder(state.values.folders(), folder)...)
	}))
}
