// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package terminal finds the terminal gofi opens its TUI in, as the freedesktop Default Terminal
// Execution Specification proposes. The terminals are the desktop entries of the
// TerminalEmulator category. The xdg-terminals.list files in the XDG config and data folders
// list the preferred ones. Each terminal's entry says how it runs a command. Without a preferred
// terminal, one of the current desktop comes first. The package reads files alone and runs
// nothing.
package terminal
