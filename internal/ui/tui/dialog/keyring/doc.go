// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package keyring holds the No keyring available dialog. It shows in place of a flow that keeps
// credentials when the OS keyring cannot be reached, and it names the keyring in the OS's own
// words. The user picks the encrypted secrets file, a retry or a skip. The choice comes back to
// the TUI as a [PickedMsg] with the flow that waits for it.
package keyring
