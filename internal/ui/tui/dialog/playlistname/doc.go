// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package playlistname holds the dialogs that name one of gofi's own playlists: New playlist,
// which creates it, and Rename playlist, which renames it. Both show over the main panel. Their
// save runs outside the update loop through the function the TUI hands them, and what follows a
// save that went through is the TUI's own command.
package playlistname
