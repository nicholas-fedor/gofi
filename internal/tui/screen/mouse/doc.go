// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package mouse turns the mouse messages into what the TUI does.
//
// [Mouse] keeps the zones of the frame on screen, the last click, and the drag of the progress bar.
// It maps each click, double click, and step of the wheel to the zone under the pointer.
package mouse
