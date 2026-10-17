// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package jellyfin holds the dialogs of a Jellyfin server: Add Jellyfin, which signs in with a
// Quick Connect code the user approves in Jellyfin or with a password, the same dialog signing in
// to a server already added, and the Edit dialog of a server. Their calls run outside the update
// loop through the adder and the editor the TUI hands them, and the servers they add, sign in to
// and edit come back as [signin.ServerAddedMsg] and [signin.SourceEditedMsg].
package jellyfin
