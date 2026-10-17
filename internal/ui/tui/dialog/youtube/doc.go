// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package youtube holds the dialogs of a YouTube source: Add YouTube, which checks yt-dlp and
// offers two ways the user checks on their own, a browser's cookies and a Google account whose
// code the user enters at Google's device page, the same code signing in to a source's Google
// account again, and the Edit dialog of a source. Their calls run outside the update loop
// through the adder and the editor the TUI hands them. The sources they add, sign in to and edit
// come back as [AddedMsg], of the type the TUI lists them as, and a Google sign-in whose secrets
// store does not answer hands over to the TUI as [SecretsMsg].
package youtube
