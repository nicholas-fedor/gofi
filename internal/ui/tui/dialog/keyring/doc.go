// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package keyring holds the No keyring available dialog, which shows in place of a flow that
// keeps credentials when the OS keyring cannot be reached, in the OS's own words for its
// keyring. The user picks the encrypted secrets file, a retry or a skip, and the choice comes
// back to the TUI as a [PickedMsg] with the flow that waits for it.
package keyring
