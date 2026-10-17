// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package confirm holds the confirm dialog: a title, its lines of text, and Cancel and an action
// at its bottom right, such as the dialogs that ask before a music folder is removed, before a
// scrobbling service is unlinked and before the theme editor's changes are discarded. A [Panel]
// shows one over the main panel, as the dialog that asks before one of gofi's own playlists is
// deleted does.
package confirm
