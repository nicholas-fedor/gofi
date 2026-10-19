// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package terminal finds the terminal gofi opens its TUI in, as the freedesktop Default Terminal
// Execution Specification proposes: the terminals are the desktop entries of the TerminalEmulator
// category, the xdg-terminals.list files in the XDG config and data folders name the preferred
// ones, and each terminal's entry says how it runs a command. Where nothing names one, a terminal
// of the current desktop comes first. It reads files alone and runs nothing.
package terminal
