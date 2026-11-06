// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package systemd

import (
	"errors"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
)

// User is gofi's systemd user service, as the user's systemd manager runs it. It reaches the
// manager through a session bus connection it shares, and never dials one of its own.
type User struct {
	// session is the session bus connection the calls share.
	session *bus.Session
}

// Unit is the name of gofi's systemd user unit, which runs gofi serve.
const Unit = "gofi.service"

var (
	// ErrUnsupported is returned on systems without systemd user services.
	ErrUnsupported = errors.New("no systemd user services on this system")
	// ErrNoCommand is returned for a transient unit with nothing to run.
	ErrNoCommand = errors.New("no command to run")
)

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
