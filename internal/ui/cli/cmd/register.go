// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"github.com/spf13/cobra"

	debugCmd "github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/debug"
	doctorCmd "github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/doctor"
	versionCmd "github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/version"
)

// registerCmds registers all subcommands on the root command.
func registerCmds(rootCmd *cobra.Command) {
	rootCmd.AddCommand(
		debugCmd.NewCommand(),
		doctorCmd.NewCommand(),
		versionCmd.NewCommand(),
	)
}
