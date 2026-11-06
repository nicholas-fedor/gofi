// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// DialogSpec opens the dialog a view's ask names, over the runtime. Each dialog package owns the
// specs of its dialogs, and the TUI lists them. A spec reports false for a message that is no ask
// of it, and may answer an ask with no dialog, such as one for a library gofi does not keep here.
type DialogSpec func(rt *Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool)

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
