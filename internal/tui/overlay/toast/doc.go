// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package toast holds the stack of notifications drawn over the main panel:
//   - the toasts it shows.
//   - how a push replaces a repeated toast and makes room in a full stack.
//   - the timers that take info and warning toasts away.
//   - the copy of the warnings for a server that needs signing in to.
//   - the pushes of failure toasts, with the copy [ask.Failure] gives them.
//   - their drawing.
//
// What a toast says is its caller's.
package toast
