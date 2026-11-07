// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	tea "charm.land/bubbletea/v2"
)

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
