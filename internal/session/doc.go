// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package session opens what a gofi process needs to own its data directory: the instance lock,
// the database and the settings. A read-only session opens the database and the settings to
// read them without the lock, for the commands that only read.
package session
