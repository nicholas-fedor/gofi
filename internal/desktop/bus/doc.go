// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package bus connects to the desktop's D-Bus session bus.
//
// The desktop integrations share it through one [Session]. The package has the rules they follow on
// it:
//   - a name is owned without queueing.
//   - a signal that cannot be sent is dropped.
//   - an integration's objects are taken back when it stops.
//
// The bus is found through DBUS_SESSION_BUS_ADDRESS, or else as the bus socket in the XDG runtime
// directory. A session without either has no bus, and nothing starts one.
package bus
