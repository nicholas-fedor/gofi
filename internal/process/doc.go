// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package process hardens the gofi process as it starts.
//
// gofi holds credentials in memory while it plays from a server, so other programs the user runs
// may not attach to it or read its memory where the OS lets a process refuse that. Under a soft
// memory limit, the garbage collector works harder before a hostile feed or file bloats the heap.
package process
