// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package chrome holds what the TUI draws around the open view.
//
// It arranges the regions of each layout and draws the toasts and the help overlay over them.
// Packages header, tabstrip and sidebar draw the title bar, the tab strip and the sidebar. Packages
// player/full, player/compact and player/mini draw the player of each layout, and package upnext
// draws the Up next panel and the queue above the Mini player. The chrome marks its parts with the
// zones this package and the region packages declare. It marks the help overlay with the zone
// overlay/help declares. The TUI maps a click on each zone to what it does.
package chrome
