// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package paint paints the sixel and iTerm2 images a frame places, once the frame is on the screen.
//
// The painter draws the images over the cells the frame reserves for them. They are encoded before
// they reach it, so painting them does not hold up the update loop. It reads each picture's tag as
// an [Image] and paints those that hold one.
package paint
