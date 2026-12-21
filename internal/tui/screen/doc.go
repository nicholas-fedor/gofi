// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package screen is the TUI's root model, where alone the regions of the screen meet.
//
// [Model], which the TUI root builds, holds the main panel, the players' transport keys, the Up
// next panel, the dialogs, the toasts, the covers, the themes, and the quit rules.
//
// It routes each message to the first of them that takes it, moves the focus between the panels,
// handles the global keys, and keeps the zones and the pictures of the frame it draws. Package
// screen/frame builds what each region shows, package screen/mouse maps the clicks, and package
// screen/themes paints the screen.
package screen
