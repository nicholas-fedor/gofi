// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package owner gives a command's cobra run function the session it runs with. A command that
// only reads opens a read-only session beside a running gofi. A command that keeps credentials
// holds the instance lock in a session of its own for its length.
package owner
