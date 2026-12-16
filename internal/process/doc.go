// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package process hardens the gofi process as it starts.
//
// gofi holds credentials in memory while it plays from a server, so other programs the user runs
// may not attach to it or read its memory where the OS lets a process refuse that. A soft memory
// limit has the garbage collector run more often, and return memory to the OS sooner, as the heap
// nears it, which bounds how far a hostile feed or file grows the heap.
package process
