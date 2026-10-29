// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package graphics finds how a terminal can draw cover art at its own pixel resolution: with
// kitty graphics, with sixel, or only as half blocks. It builds the probe the TUI sends the
// terminal and takes in the terminal's answers. Then it picks the protocol the ui.cover_art
// setting and those answers allow. Inside tmux it asks the terminal tmux runs in, through tmux's
// passthrough. The package is pure: it writes nothing to the terminal itself.
package graphics
