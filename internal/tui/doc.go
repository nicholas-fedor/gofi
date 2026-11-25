// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tui is gofi's terminal interface. It draws the locked Penpot design and drives the
// playback controller.
//
// [New] reads what the TUI starts with and has package assembly build the root model from the
// [assembly.Options] that internal/app fills. The options carry the sources startup connected and
// the keepers of what gofi keeps. [Run] runs the model in a bubbletea program until the user quits.
// The keepers tell the TUI of the changes made outside it through the changes bus, which each model
// follows for its lifetime.
package tui
