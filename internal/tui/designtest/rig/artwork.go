// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

// Farewell returns what the TUI writes to the terminal as it quits.
//
// The TUI's program writes it on the way out. It holds the sequences that delete every kitty
// graphics image the TUI uploaded, or "" when the TUI uploaded none.
//
// Returns:
//   - string: the sequences.
func (r *Rig) Farewell() string {
	return r.model.Farewell()
}
