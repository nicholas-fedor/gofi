// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"github.com/nicholas-fedor/gofi/internal/tui/screen"
)

// Screen returns the TUI's root model, for a test that asks it what it keeps between messages.
//
// A test reads from it the command the TUI starts with and the frame drawn anew. It also makes the
// TUI ready for another terminal and reads what the TUI writes as it quits.
//
// Returns:
//   - *screen.Model: the model.
func (r *Rig) Screen() *screen.Model {
	return r.model.Model
}
