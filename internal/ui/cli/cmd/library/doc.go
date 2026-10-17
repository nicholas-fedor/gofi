// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package library holds the library command, which indexes the local music folders and searches
// what they hold. While gofi runs, a scan goes through it over its socket, so the running gofi
// scans as the one writer of its database and lists what it found at once. Otherwise the command
// scans under the instance lock. A search reads the database alongside a running gofi.
package library
