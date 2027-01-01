// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package graphics finds whether a terminal can draw cover art at its own pixel resolution with
// kitty graphics or with sixel, or only as half blocks.
//
// It takes in the terminal's answers to the probe and picks the protocol the ui.cover_art setting and
// those answers allow. The package writes nothing to the terminal itself.
package graphics
