// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tty

import (
	"slices"
	"strings"
)

// envNames are the environment variables that cross the socket when a gofi attaches, which tell
// what the terminal can draw. No other variable does.
var envNames = []string{
	"TERM", "COLORTERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TMUX", "STY", "ZELLIJ", "NO_COLOR",
	"CLICOLOR", "CLICOLOR_FORCE", "LANG", "LC_ALL", "LC_CTYPE", "WT_SESSION",
}

// envPrefixes start the names of the variables terminals set to name themselves, which cross
// the socket too.
var envPrefixes = []string{"KITTY_", "GHOSTTY_", "WEZTERM_", "KONSOLE_", "VTE_"}

// TerminalEnv returns the variables of env that tell what the terminal can draw. The attaching
// gofi sends only these, and gofi serve keeps only these of what it is sent.
//
// Parameters:
//   - env: the environment, as [os.Environ] gives it.
//
// Returns:
//   - []string: the variables that tell what the terminal can draw, such as TERM or
//     KITTY_WINDOW_ID, in env's order.
func TerminalEnv(env []string) []string {
	kept := make([]string, 0, len(envNames))

	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		named := slices.Contains(envNames, name)
		prefixed := slices.ContainsFunc(envPrefixes, func(prefix string) bool {
			return strings.HasPrefix(name, prefix)
		})

		if named || prefixed {
			kept = append(kept, entry)
		}
	}

	return kept
}
