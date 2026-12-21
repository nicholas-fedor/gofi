// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package canvas is a fixed grid of terminal cells.
//
// The TUI draws every frame onto a canvas cell by cell, like the design grid, and then renders the
// canvas to ANSI text. As it draws, it marks the zones the pointer can hit, and a click is looked
// up in the frame it was made on.
package canvas
