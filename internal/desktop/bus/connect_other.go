// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package bus

import (
	"context"

	"github.com/godbus/dbus/v5"
)

// Supported reports that only Linux runs the session bus integrations.
const Supported = false

// Connect reaches no bus, since the desktop integrations that use the session bus are Linux only.
//
// Parameters:
//   - ctx: unused.
//
// Returns:
//   - *dbus.Conn: nil.
//   - error: a failure wrapping [followers.ErrUnavailable].
func Connect(context.Context) (*dbus.Conn, error) {
	return nil, errUnreachable
}
