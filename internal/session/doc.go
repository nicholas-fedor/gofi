// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package session opens the instance lock, the database, and the settings, which a gofi process
// needs to own its data directory. A read-only session opens the database and the settings to read
// them without the lock, for the commands that only read.
//
// The package also runs a command on a data directory. A command that changes what the directory
// keeps goes through the running gofi, the one writer of its database. When none runs, the command
// holds the instance lock in a session of its own.
package session
