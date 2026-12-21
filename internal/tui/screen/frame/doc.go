// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package frame builds what each region of the screen shows in a frame, and draws the regions.
//
// [Regions] holds which panel has focus and builds the [Values] of each frame from the main panel,
// the Up next panel, the dialogs, the toasts, the covers, and the help overlay.
//
// [Draw] arranges the regions of each layout and draws the toasts, the dialogs, and the help
// overlay over them.
//
// The title bar, the tab strip, and the sidebar are each drawn by a package of their own. Packages
// player/full, player/compact, and player/mini draw the player of each layout, and the Up next
// panel's package draws that panel and the queue above the Mini player.
//
// Each region marks its parts with the zones its package declares, and the screen maps a click on
// each zone to what it does.
package frame
