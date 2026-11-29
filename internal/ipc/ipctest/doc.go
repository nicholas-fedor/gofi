// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ipctest plays a running gofi for the tests of the commands that reach it over its
// socket. It holds a data directory's instance lock and serves the directory's socket, as the
// running gofi does. A command that takes the lock to change the database itself then fails. A
// command that only reads the database still works.
//
// It also hands a test the queue item a podcast play gives the player, as the play method makes
// it on a socket of its own.
package ipctest
