// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package account holds the one dialog that adds a source, signs in to it again and edits it,
// for each kind of source its [Kind] declares: the sign-in methods it offers, each with its
// form's fields and their copy, and the code a method's sign-in waits on while the user approves
// it. Its calls run outside the update loop through the accounts the TUI hands
// it, and the sources it adds, signs in to and edits come back as [signin.ServerAddedMsg] and
// [signin.SourceEditedMsg].
package account
