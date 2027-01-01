// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tty

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"time"
)

// Terminal is the terminal of a gofi that attached to the one running in the background, which runs
// the TUI on it.
type Terminal struct {
	// In reads the terminal's keys.
	In *os.File
	// Out writes to the terminal.
	Out *os.File
	// Resized delivers the terminal's latest size each time it changes.
	Resized <-chan Size
	// Env is the attached gofi's environment, which tells what the terminal can draw.
	Env []string
	// Size is the terminal's size when it attached.
	Size Size
}

// Size is the size of a terminal in cells.
type Size struct {
	// Width is the number of columns.
	Width int `json:"width"`
	// Height is the number of rows.
	Height int `json:"height"`
}

// Attacher runs the TUI on the terminals that attach to gofi serve.
//
//nolint:iface // Attacher is a shared contract. The socket server consumes it and the TUI host implements it.
type Attacher interface {
	// Attach runs the TUI on term until it closes or ctx is canceled. It is done with term
	// [LeaveTime] after that at the latest. It returns [ErrReplaced] when another terminal
	// attached in its place.
	Attach(ctx context.Context, term *Terminal) error
}

// LeaveTime is how long the TUI has to quit once the gofi whose terminal it runs on is done.
const LeaveTime = 2 * time.Second

// ErrReplaced is returned when another terminal took the TUI over.
var ErrReplaced = errors.New("gofi opened in another terminal")

// envNames are the only environment variables that cross the socket when a gofi attaches, which
// tell what the terminal can draw. A tmux pane has its own allow-passthrough option, so its ID is one
// of them.
var envNames = []string{
	"TERM", "COLORTERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TMUX", "TMUX_PANE", "STY", "ZELLIJ",
	"NO_COLOR", "CLICOLOR", "CLICOLOR_FORCE", "LANG", "LC_ALL", "LC_CTYPE", "WT_SESSION",
}

// envPrefixes start the names of the variables terminals set to name themselves, which cross the
// socket too.
var envPrefixes = []string{"KITTY_", "GHOSTTY_", "WEZTERM_", "KONSOLE_", "VTE_"}

// TerminalEnv returns the variables of env that tell what the terminal can draw. The attaching gofi
// sends only these, and gofi serve keeps only these of what it is sent.
//
// Parameters:
//   - env: the environment.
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
