// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package bus connects to the desktop's D-Bus session bus.
//
// The desktop integrations share it through one [Session]. The package has the rules they follow on
// it: names owned without queueing, signals that are dropped when they cannot be sent, and objects
// taken back when an integration stops.
//
// The bus is found through DBUS_SESSION_BUS_ADDRESS, or else as the bus socket in the XDG runtime
// directory. A session without either has no bus, and nothing starts one.
package bus
