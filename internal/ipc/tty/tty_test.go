// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tty

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTerminalEnv covers the variables that cross the socket. Only the ones that tell what the
// terminal draws do.
func TestTerminalEnv(t *testing.T) {
	t.Parallel()

	got := TerminalEnv([]string{
		"TERM=xterm-kitty", "HOME=/home/user", "KITTY_WINDOW_ID=3", "GITHUB_TOKEN=secret", "COLORTERM=truecolor",
		"TMUX=/tmp/tmux", "TMUX_PANE=%1", "LANG=C.UTF-8", "PATH=/usr/bin", "KONSOLE_VERSION=240802",
	})

	assert.Equal(t, []string{
		"TERM=xterm-kitty", "KITTY_WINDOW_ID=3", "COLORTERM=truecolor", "TMUX=/tmp/tmux", "TMUX_PANE=%1",
		"LANG=C.UTF-8", "KONSOLE_VERSION=240802",
	}, got)
}
