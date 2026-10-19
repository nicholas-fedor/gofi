// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package systemd

import "context"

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
//   - error: always [ErrUnsupported].
func (User) Start(context.Context) error {
	return ErrUnsupported
}

// Enabled reports that this system has no gofi user service to enable.
//
// Parameters:
//   - _: the context, unused.
//
// Returns:
//   - bool: always false.
//   - error: always [ErrUnsupported].
func (User) Enabled(context.Context) (bool, error) {
	return false, ErrUnsupported
}

// Enable fails, since this system has no systemd user services.
//
// Parameters:
//   - _: the context, unused.
//
// Returns:
//   - error: always [ErrUnsupported].
func (User) Enable(context.Context) error {
	return ErrUnsupported
}

// Disable fails, since this system has no systemd user services.
//
// Parameters:
//   - _: the context, unused.
//
// Returns:
//   - error: always [ErrUnsupported].
func (User) Disable(context.Context) error {
	return ErrUnsupported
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
//   - error: always [ErrUnsupported].
func (User) StartTransient(context.Context, string, string, []string) error {
	return ErrUnsupported
}
