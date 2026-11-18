// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sixel paints the sixel images a frame places, once the frame is on the screen.
//
// The screen's renderer knows nothing of sixel images, so the painter draws them over the cells
// the frame reserves for them. It reads each picture's tag as an [Image] and paints those that
// hold one.
package sixel
