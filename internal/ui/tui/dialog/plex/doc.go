// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package plex holds the dialogs of a Plex server: Link Plex, which shows the code the user
// enters at plex.tv/link and counts down while it waits for approval, then lists the account's
// servers to choose from, the same dialog linking a Plex source again, and the Edit dialog of a
// server, which renames it or hands over to Link Plex. Their calls run outside the update loop
// through the linker and the editor the TUI hands them, and the servers they add, link again and
// rename come back as [signin.ServerAddedMsg] and [signin.SourceEditedMsg].
package plex
