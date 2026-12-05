// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package player draws the player bar of every layout around the button row it shares.
//
// It draws these parts:
//   - the info line and the info block.
//   - the progress bar and the live row of a radio station.
//   - the next track beside them.
//   - the divider of the mini layout, with its Next label.
//
// It draws from the playback state, the palette, the area and the control icon pictures it is
// handed. The button row comes from the transport package. It marks its parts with its own zone
// tags, and the caller acts on a click on each. A [SeekDrag] follows a drag of the progress bar.
//
// The screen hands each player a [Playing] value, which says what the player shows.
package player
