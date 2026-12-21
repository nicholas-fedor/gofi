// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package local holds the local command.
//
// It indexes the music folders of the local files and searches what they hold.
//
// While gofi runs, a scan goes through it over its socket. The running gofi then scans as the one
// writer of its database and lists what it found at once. Otherwise the command scans under the
// instance lock.
//
// A search reads the database alongside a running gofi.
package local
