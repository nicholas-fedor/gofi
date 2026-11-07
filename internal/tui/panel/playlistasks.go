// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	tea "charm.land/bubbletea/v2"
)

// NewPlaylistMsg asks for the New playlist dialog, which creates one of gofi's own playlists.
type NewPlaylistMsg struct {
	// Then follows the new playlist with its name, such as by adding to it what the Add to
	// playlist menu was asked to add, or is nil for nothing more.
	Then func(name string) tea.Cmd
}

// RenamePlaylistMsg asks for the Rename playlist dialog of one of gofi's own playlists.
type RenamePlaylistMsg struct {
	// Name is the playlist's name.
	Name string
}

// DeletePlaylistMsg asks before one of gofi's own playlists is deleted.
type DeletePlaylistMsg struct {
	// Delete deletes the playlist, as the question shows it.
	Delete func() tea.Cmd
	// Title is the playlist's name.
	Title string
	// Details are the playlist's track count and length, as the question shows them.
	Details string
}
