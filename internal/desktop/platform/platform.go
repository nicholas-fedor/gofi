// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package platform

// Features are the desktop features a system supports.
type Features struct {
	// Integrations reports whether the session bus integrations run, as they do on Linux alone.
	// Those are the media controls, the desktop's notifications, the tray icon, and the Plasma
	// widget, with the systemd service and the terminal that opens the TUI from the desktop.
	Integrations bool
	// Attach reports whether a terminal can open the TUI of gofi serve, which takes a Unix system.
	Attach bool
}
