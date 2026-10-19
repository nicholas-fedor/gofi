// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// TestRegisterCmds covers registering every subcommand on the root command.
func TestRegisterCmds(t *testing.T) {
	t.Parallel()

	rootCmd := &cobra.Command{Use: "gofi"}
	registerCmds(rootCmd, &root.Flags{}, accounts.Connector{}, nil)

	names := make([]string, 0, len(rootCmd.Commands()))
	for _, sub := range rootCmd.Commands() {
		names = append(names, sub.Name())
	}

	assert.ElementsMatch(t, []string{
		"auth", "config", "debug", "doctor", "favorite", "history", "library", "playlist", "podcast", "radio",
		"scrobble", "serve", "source", "theme", "version",
		"play", "pause", "resume", "toggle", "stop", "next", "prev", "seek", "volume", "repeat",
		"shuffle", "status", "queue", "quit",
	}, names)
}
