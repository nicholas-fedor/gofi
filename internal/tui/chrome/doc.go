// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package chrome holds what the TUI draws around the open view: the header with its breadcrumb,
// search box and help hint, the tab strip, the sidebar, the players and the Up next panel, the
// toasts and the help overlay. The chrome marks its parts with the zones this package and package
// player declare. It marks the help overlay with the zone overlay/help declares. The TUI maps a
// click on each zone to what it does.
package chrome
