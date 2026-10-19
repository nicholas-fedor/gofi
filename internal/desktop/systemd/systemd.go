// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package systemd

import "errors"

// User is gofi's systemd user service, as the user's systemd manager runs it.
type User struct{}

// Unit is the name of gofi's systemd user unit, which runs gofi serve.
const Unit = "gofi.service"

var (
	// ErrUnsupported is returned on systems without systemd user services.
	ErrUnsupported = errors.New("no systemd user services on this system")
	// ErrNoCommand is returned for a transient unit with nothing to run.
	ErrNoCommand = errors.New("no command to run")
)
