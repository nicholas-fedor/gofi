// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package secrets keeps credentials in the OS keyring, or in an age-encrypted file the user chose
// instead. The package never falls back to plaintext, and when the chosen store is unavailable,
// every call fails.
//
// Each credential field is its own item, named like "source/3/token", which keeps every item under
// the OS size limits. Values are passed as [Secret], which never prints or encodes its value.
// [Replace] stores items together with the write that records them, and puts the items back when
// that write fails.
//
// Which store to open is the user's [Choice], which the caller hands in. [Terminal] opens it before
// the TUI takes the terminal, and [Locked] opens it while the TUI holds it. [KeepInFile] moves
// credentials to the encrypted file when the user picks it.
package secrets
