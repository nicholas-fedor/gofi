// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package mini draws the Mini player, anchored at the bottom of the window.
//
// It draws the short player, the one-line player or the block player, as the window's size
// picks, from the [player.Playing] value the screen passes it. It draws the title bar above them
// when the window has room. The caller draws the queue between the title bar and the divider,
// whose row Draw returns.
package mini
