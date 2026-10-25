// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tty describes the terminal a gofi hands to gofi serve when it attaches, which gofi
// serve runs the TUI on, and the [Attacher] that runs it. The socket server, the TUI host and
// the attaching client share these types without depending on one another.
package tty
