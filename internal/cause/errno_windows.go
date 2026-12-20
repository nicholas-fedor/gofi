// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cause

import (
	"errors"

	"golang.org/x/sys/windows"
)

// refused reports whether a failure is a connection the server refused.
//
// Winsock reports it as WSAECONNREFUSED (10061). See
// https://learn.microsoft.com/en-us/windows/win32/winsock/windows-sockets-error-codes-2.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether the connection was refused.
func refused(err error) bool {
	return errors.Is(err, windows.WSAECONNREFUSED)
}

// unreachable reports whether a failure is a network or a host with no route to it.
//
// Winsock reports them as WSAENETUNREACH (10051) and WSAEHOSTUNREACH (10065). See
// https://learn.microsoft.com/en-us/windows/win32/winsock/windows-sockets-error-codes-2.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether there was no route.
func unreachable(err error) bool {
	return errors.Is(err, windows.WSAENETUNREACH) || errors.Is(err, windows.WSAEHOSTUNREACH)
}

// diskFull reports whether a failure is a disk with no space left.
//
// Windows reports it as ERROR_DISK_FULL (112) or ERROR_HANDLE_DISK_FULL (39). See
// https://learn.microsoft.com/en-us/windows/win32/debug/system-error-codes--0-499-.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether the disk is full.
func diskFull(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}
