// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	tea "charm.land/bubbletea/v2"
)

// SecretsMsg asks the TUI to deliver Then once the secrets store is open, so the user types no
// password into a dialog whose credentials have nowhere to go. A keyring that cannot be reached
// offers the encrypted secrets file in its place.
type SecretsMsg struct {
	// Then is the ask to deliver once the store is open, such as the one that opens a sign-in.
	Then tea.Msg
	// Err is why the store refused a call already, which the TUI answers as a check that failed,
	// or nil to check the store first.
	Err error
}

// StoreChangedMsg tells every view that credentials now go to another store, so a view that shows
// what the store keeps reads it again.
type StoreChangedMsg struct{}
