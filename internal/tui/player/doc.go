// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package player draws the player bar of every layout and its parts:
//   - the info line and the info block.
//   - the transport controls with the shuffle and repeat icons, and the volume.
//   - the progress bar and the live row of a radio station.
//   - the next track beside them.
//   - the up next list of the mini layout and the Up next panel of wide windows.
//
// It draws from the playback state, the palette, the area and the mode icon pictures it is
// handed. It marks its parts with its own zone tags, and the caller acts on a click on each.
package player
