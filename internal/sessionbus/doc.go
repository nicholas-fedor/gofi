// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sessionbus connects to the desktop's D-Bus session bus, which the media controls and
// the track notifications use.
//
// The bus is found through DBUS_SESSION_BUS_ADDRESS, or else as the bus socket in the XDG
// runtime directory. A session without either has no bus, and nothing starts one.
package sessionbus
