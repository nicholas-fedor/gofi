// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// DialogSpec is how the TUI opens a dialog package's dialogs and takes in their outcomes. Each
// dialog package owns the specs of its dialogs, and the TUI lists them.
type DialogSpec struct {
	// Open opens the dialog a view's ask names, over the runtime. It reports false for a message
	// that is no ask of it, and may answer an ask with no dialog, such as one for a library gofi
	// does not keep here.
	Open func(rt *Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool)
	// Land takes in an outcome of the dialogs, whether the dialog still shows or not, such as a
	// station added, or is nil for dialogs whose outcomes the dialog alone takes. It reports false
	// for a message that is no outcome of them.
	Land func(rt *Runtime, msg tea.Msg) (tea.Cmd, bool)
}

// LogMsg asks the TUI to log a failure a dialog shows on its own, such as a station that could
// not be added, whose dialog says why.
type LogMsg struct {
	// Err is the failure.
	Err error
	// Msg says what failed, such as could not add the station.
	Msg string
}

// AddFolderMsg asks for the Add folder dialog, which hands the folder it adds to Keep.
type AddFolderMsg struct {
	// Keep adds a folder to the music folders.
	Keep func(root string) tea.Cmd
}

// RemoveFolderMsg asks before a music folder is removed.
type RemoveFolderMsg struct {
	// Remove removes the folder from the music folders.
	Remove func() tea.Cmd
	// Folder is the folder.
	Folder string
	// Others reports whether other music folders stay, whose rescan drops the folder's tracks.
	Others bool
}
