// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package account holds the one dialog that adds a source, signs in to it again, and edits it.
//
// The dialog serves each kind of source its [kind.Kind] declares. The kind gives the sign-in
// methods it offers, each with its form's fields and their copy, and the code a method's sign-in
// waits on while the user approves it.
//
// The dialog runs the steps of a sign-in, each with a state of its own:
//   - the form of the fields.
//   - the wait for a code.
//   - the choice among the options an approval offers.
//   - the wait for the browser to come back.
//
// A kind may bring a form of its own. The dialog shows it in place of the fields until the code it
// asked for shows alone.
//
// The dialog's calls run outside the update loop through the accounts the TUI hands it. The sources
// it adds, signs in to, and edits come back as [ask.ServerAddedMsg] and [ask.SourceEditedMsg]. A
// call that finds the secrets store closed asks the TUI to open it.
//
// A kind that is no source adds or links through the [kind.Target] its dialog is given, whose calls
// end in an [Ended].
package account
