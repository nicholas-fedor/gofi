// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package chrome holds what the TUI draws around the open view.
//
// It arranges the regions of each layout. It draws the sidebar, the players and the Up next
// panel, the toasts and the help overlay, and has packages header and tabstrip draw the title bar
// and the tab strip. The chrome marks its parts with the zones this package and packages header,
// tabstrip and player declare. It marks the help overlay with the zone overlay/help declares. The
// TUI maps a click on each zone to what it does.
package chrome
