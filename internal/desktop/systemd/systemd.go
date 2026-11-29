// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package systemd

import (
	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
)

// User is gofi's systemd user service, as the user's systemd manager runs it. It reaches the
// manager through a session bus connection it shares, and never dials one of its own.
type User struct {
	// session is the session bus connection the calls share.
	session *bus.Session
}

// NewUser returns gofi's user service, reached through session.
//
// Parameters:
//   - session: the session bus connection the calls share.
//
// Returns:
//   - User: the service.
func NewUser(session *bus.Session) User {
	return User{session: session}
}
