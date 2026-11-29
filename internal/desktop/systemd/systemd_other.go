// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package systemd

import (
	"context"
	"errors"
)

// errUnsupported is returned on systems without systemd user services.
var errUnsupported = errors.New("no systemd user services on this system")

// Installed reports that this system has no gofi user service.
//
// Parameters:
//   - _: the context, unused.
//
// Returns:
//   - bool: always false.
//   - error: always nil.
func (User) Installed(context.Context) (bool, error) {
	return false, nil
}

// Start fails, since this system has no systemd user services.
//
// Parameters:
//   - _: the context, unused.
//
// Returns:
//   - error: always a refusal, since the system has no systemd user services.
func (User) Start(context.Context) error {
	return errUnsupported
}

// Enabled reports that this system has no gofi user service to enable.
//
// Parameters:
//   - _: the context, unused.
//
// Returns:
//   - bool: always false.
//   - error: always a refusal, since the system has no systemd user services.
func (User) Enabled(context.Context) (bool, error) {
	return false, errUnsupported
}

// Enable fails, since this system has no systemd user services.
//
// Parameters:
//   - _: the context, unused.
//
// Returns:
//   - error: always a refusal, since the system has no systemd user services.
func (User) Enable(context.Context) error {
	return errUnsupported
}

// Disable fails, since this system has no systemd user services.
//
// Parameters:
//   - _: the context, unused.
//
// Returns:
//   - error: always a refusal, since the system has no systemd user services.
func (User) Disable(context.Context) error {
	return errUnsupported
}

// StartTransient fails, since this system has no systemd user services.
//
// Parameters:
//   - _: the context, unused.
//   - _: the unit's name, unused.
//   - _: the description, unused.
//   - _: the command line, unused.
//
// Returns:
//   - error: always a refusal, since the system has no systemd user services.
func (User) StartTransient(context.Context, string, string, []string) error {
	return errUnsupported
}
