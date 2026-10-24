// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tui is gofi's terminal interface. It draws the locked Penpot design and drives the
// playback controller.
//
// [New] builds the root model from the [Options] internal/app fills with the sources startup
// connected and the keepers of what gofi keeps, and [Run] runs it in a bubbletea program until
// the user quits. The keepers tell the running TUI of the changes made outside it through a
// [changes.Hub], which [Run] attaches each program to.
package tui
