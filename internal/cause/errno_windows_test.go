// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cause

import "golang.org/x/sys/windows"

// The errors Windows reports the failures as, which match none of the POSIX values in [syscall].
const (
	errRefused         = windows.WSAECONNREFUSED
	errNetUnreachable  = windows.WSAENETUNREACH
	errHostUnreachable = windows.WSAEHOSTUNREACH
	errDiskFull        = windows.ERROR_DISK_FULL
)
