// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package account holds the one dialog that adds a source, signs in to it again and edits it. It
// serves each kind of source its [Kind] declares. The Kind declares the sign-in methods it offers,
// each with its form's fields and their copy, and the code a method's sign-in waits on while the
// user approves it. A kind may bring a form of its own, as YouTube does, which the dialog shows in
// place of the fields until the code it asked for shows alone. The dialog's calls run outside the
// update loop through the accounts the TUI hands it. The sources it adds, signs in to and edits
// come back as [signindialog.ServerAddedMsg] and [signindialog.SourceEditedMsg]. A call that
// finds the secrets store closed asks for it with a [SecretsMsg].
package account
