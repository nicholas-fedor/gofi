// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package secrets keeps credentials in the OS keyring, or in an age-encrypted file the user
// chose instead. Nothing here falls back to plaintext: when the chosen store is unavailable,
// every call fails.
//
// Each credential field is its own item, named like "source/3/token", which keeps every item
// under the OS size limits. Values travel as [Secret], which never prints or encodes its value.
package secrets
