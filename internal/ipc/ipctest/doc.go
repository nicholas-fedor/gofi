// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ipctest plays a running gofi for the tests of the commands that reach it over its
// socket: it holds a data directory's instance lock and serves the directory's socket, as the
// running gofi does, so a command that takes the lock to change the database itself fails, while
// a command that only reads the database still can.
package ipctest
