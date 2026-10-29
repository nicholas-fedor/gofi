// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package confirm holds the confirm dialog. It shows a title and its lines of text, with Cancel
// and an action at its bottom right. Confirm dialogs ask before changes such as these:
//   - a music folder is removed.
//   - a scrobbling service is unlinked.
//   - the theme editor's changes are discarded.
//
// A [Panel] shows one over the main panel, as the dialog that asks before one of gofi's own
// playlists is deleted does.
package confirm
