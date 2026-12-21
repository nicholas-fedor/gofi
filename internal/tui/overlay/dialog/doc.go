// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package dialog holds the contract every dialog of the TUI shares:
//   - the interface the TUI calls an open dialog through and the layouts a dialog shows in.
//   - the spec each dialog package opens its dialogs with and the runtime their work runs under.
//   - the outcomes of a dialog's calls and how the dialog claims its own.
//   - the zones of a dialog's controls, of the theme editor's, and of what is beneath it.
//   - the part of the window the dialogs and the help overlay show over.
//
// Package box draws the dialog's box, fits it, and draws the confirm box.
package dialog
