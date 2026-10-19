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
