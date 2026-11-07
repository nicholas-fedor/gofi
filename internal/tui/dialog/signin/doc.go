// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package signin holds what the source dialogs share with each other and with the dialogs that
// link the scrobbling services. The source dialogs are those that add or edit a source and those
// that sign in to one again. What they share is:
//   - the source a dialog opens on.
//   - the outcomes of adding a server, of saving an edit and of linking a scrobbling service.
//     The TUI takes these in whether the dialog still shows or not.
//   - the sign-in code in its box.
//   - the line that names the page to visit, and the form of a link dialog below it.
//   - their copy.
package signin
