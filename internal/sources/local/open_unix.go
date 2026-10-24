// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package local

import "syscall"

// openNoWait opens a named pipe or a device without waiting for it, which a regular file's reads
// ignore.
const openNoWait = syscall.O_NONBLOCK
