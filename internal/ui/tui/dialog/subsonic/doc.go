// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package subsonic holds the dialogs of a Navidrome or other Subsonic server: Add Navidrome /
// Subsonic, which tests a login and adds the server, the same dialog signing in to a server
// already added, and the Edit dialog of a server. Their calls run outside the update loop
// through the adder and the editor the TUI hands them, and the servers they add, sign in to and
// edit come back as [signin.ServerAddedMsg] and [signin.SourceEditedMsg].
package subsonic
