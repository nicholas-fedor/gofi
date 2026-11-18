// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package chrome holds what the TUI draws around the open view.
//
// It arranges the regions of each layout. It draws the players and the Up next panel, the toasts
// and the help overlay. Packages header, tabstrip and sidebar draw the title bar, the tab strip and
// the sidebar. The chrome marks its parts with the zones this package and packages header,
// tabstrip, sidebar and player declare. It marks the help overlay with the zone overlay/help
// declares. The TUI maps a click on each zone to what it does.
package chrome
