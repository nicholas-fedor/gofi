// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tabstrip draws the compact layout's tab strip, one tab per view of the main panel.
//
// It draws the tabs it is handed and keeps no state. It marks each tab with its own zone tag, and
// the caller opens the tab's view on a click.
package tabstrip
