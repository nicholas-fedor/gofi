// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package cause

import (
	"errors"
	"syscall"
)

// refused reports whether a failure is a connection the server refused, which the system reports as
// ECONNREFUSED.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether the connection was refused.
func refused(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED)
}

// unreachable reports whether a failure is a network or a host with no route to it, which the
// system reports as ENETUNREACH or EHOSTUNREACH.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether there was no route.
func unreachable(err error) bool {
	return errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH)
}

// diskFull reports whether a failure is a disk with no space left, which the system reports as
// ENOSPC.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether the disk is full.
func diskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC)
}
