// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package platform

import "github.com/nicholas-fedor/gofi/internal/ipc"

// Features are the desktop features a system supports.
type Features struct {
	// Integrations reports whether the session bus integrations run: the media controls, the
	// notifications, the tray icon and the Plasma widget, with the systemd service and the
	// terminal that opens the TUI from the desktop. Only Linux has them.
	Integrations bool
	// Attach reports whether a terminal can open the TUI of gofi serve, which takes a Unix
	// system.
	Attach bool
}

// Here returns the features of the running system.
//
// Returns:
//   - Features: its features.
func Here() Features {
	return Features{Integrations: integrations, Attach: ipc.CanAttach()}
}

// All returns every feature, as Linux has them.
//
// Returns:
//   - Features: every feature.
func All() Features {
	return Features{Integrations: true, Attach: true}
}
