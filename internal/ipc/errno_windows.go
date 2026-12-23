// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"errors"

	"golang.org/x/sys/windows"
)

// hungUp reports whether err is how Winsock fails a send to a peer that hung up.
//
// Go reports Winsock failures as their own error codes, which match none of the POSIX values in
// [syscall]. The send function's reference lists the three codes for a peer that closed, which are
// WSAECONNRESET (10054), WSAECONNABORTED (10053), and WSAESHUTDOWN (10058). See
// https://learn.microsoft.com/en-us/windows/win32/api/winsock2/nf-winsock2-send and
// https://learn.microsoft.com/en-us/windows/win32/winsock/windows-sockets-error-codes-2.
//
// Parameters:
//   - err: the send failure.
//
// Returns:
//   - bool: whether the peer hung up.
func hungUp(err error) bool {
	return errors.Is(err, windows.WSAECONNRESET) || errors.Is(err, windows.WSAECONNABORTED) ||
		errors.Is(err, windows.WSAESHUTDOWN)
}

// refused reports whether err is how Winsock fails a connect to a socket nobody listens on.
//
// Winsock reports it in one of these ways:
//   - WSAECONNREFUSED (10061) for a missing socket or one left behind
//   - WSAENETDOWN (10050) when the socket's directory does not exist, since a Unix socket uses no
//     network that could be down
//   - WSAEINVAL (10022) when the socket is bound but does not listen yet, as while gofi starts
//
// See
// https://learn.microsoft.com/en-us/windows/win32/api/winsock2/nf-winsock2-connect and
// https://learn.microsoft.com/en-us/windows/win32/winsock/windows-sockets-error-codes-2.
//
// Parameters:
//   - err: the connect failure.
//
// Returns:
//   - bool: whether the connect was refused.
func refused(err error) bool {
	return errors.Is(err, windows.WSAECONNREFUSED) || errors.Is(err, windows.WSAENETDOWN) ||
		errors.Is(err, windows.WSAEINVAL)
}
