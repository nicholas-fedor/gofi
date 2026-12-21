// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tray shows gofi serve in the desktop's system tray, as a StatusNotifierItem with a
// com.canonical.dbusmenu menu.
//
// The menu shows what plays, the playback controls, shuffle, repeat, Open gofi, and Quit gofi. A
// click opens the TUI, a middle click plays or pauses, and the wheel changes the volume. The
// desktop.tray setting shows or hides it. Other systems than Linux have no such tray.
package tray
