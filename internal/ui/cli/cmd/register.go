// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"github.com/spf13/cobra"

	configCmd "github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/config"
	debugCmd "github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/debug"
	doctorCmd "github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/doctor"
	versionCmd "github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/version"
	rootFlags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// registerCmds registers all subcommands on the root command.
func registerCmds(rootCmd *cobra.Command, rf *rootFlags.RootFlags) {
	rootCmd.AddCommand(
		configCmd.NewCommand(rf),
		debugCmd.NewCommand(rf),
		doctorCmd.NewCommand(),
		versionCmd.NewCommand(),
	)
}
