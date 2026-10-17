// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package soundcloud holds the dialogs of a SoundCloud account: Add SoundCloud, which takes the
// user's own app and waits for the user to allow gofi on SoundCloud, approved by the browser
// reaching gofi's redirect address or by the address it ended on pasted by hand, the same wait
// signing in to a source again, and the Edit dialog of a source, which renames it. Their calls
// run outside the update loop through the adder and the renamer the TUI hands them. The sources
// they add and sign in to come back as [AddedMsg], of the type the TUI lists them as, and a
// rename as [RenamedMsg].
package soundcloud
