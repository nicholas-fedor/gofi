// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package artwork draws the covers of albums in the TUI's art tiles. It loads the covers a frame shows
// outside the update loop and keeps the tiles drawn most recently. It draws each tile the way the
// terminal draws pictures:
//   - as kitty graphics images, whose IDs it hands out and takes back.
//   - as sixel or iTerm2 images, which it paints once the frame is on the screen.
//   - as half-block cells, two pixels to a cell, in truecolor or the nearest colors of the xterm
//     256-color palette.
//
// A tile whose cover is still loading says so. A tile without a cover shows a note.
//
// It probes the terminal for the protocol. It draws the pictures of the player's shuffle and
// repeat icons with the same graphics. What the frame shows and where is its caller's.
package artwork
