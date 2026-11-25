// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package assembly puts a TUI together from the options gofi hands it.
//
// [Options] name what the TUI works with. [ReadStart] reads what the TUI starts with, and
// [Assemble] builds every owner of the screen over them and connects the owners that reach each
// other. It is the one part of the TUI that names the views and the dialogs, through panel/tablist
// and overlay/dialog/specs, and package tui runs what it assembles.
package assembly
