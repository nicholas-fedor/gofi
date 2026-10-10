// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ipctest plays a running gofi for the tests of the commands that reach it over its
// socket: it holds a data directory's instance lock and serves the directory's socket, as the
// running gofi does, so a command that opened the database itself would fail.
package ipctest
