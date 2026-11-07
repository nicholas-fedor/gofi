// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package owner gives a command what owns its data directory. A command that only reads opens a
// read-only session beside a running gofi. A command that changes what the directory keeps goes
// through the running gofi, the one writer of its database. When none runs, the command holds the
// instance lock in a session of its own.
package owner
