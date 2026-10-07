// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package instance ensures that one gofi owns a data directory at a time.
//
// The owner holds an OS file lock, which the OS releases when the process exits for any reason,
// including a crash or kill -9. No stale lock can survive its owner.
package instance
