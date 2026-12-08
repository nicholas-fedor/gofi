// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package instance ensures that only one gofi runs on a data directory at a time.
//
// That gofi takes an OS file lock, which the OS releases when the process exits for any reason,
// including a crash or kill -9. The lock is never left behind by a process that has exited.
package instance
