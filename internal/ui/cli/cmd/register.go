// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/auth"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/config"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/control"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/debug"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/doctor"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/favorite"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/history"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/local"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/playlist"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/podcast"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/radio"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/serve"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/source"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/version"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// registerCmds registers all subcommands on the root command.
//
// Parameters:
//   - rootCmd: the root command.
//   - rootFlags: the root flags.
//   - sources: the kinds the source commands sign in with, and the yt-dlp they check.
//   - service: builds and runs the player without the TUI, for gofi serve.
func registerCmds(rootCmd *cobra.Command, rootFlags *root.Flags, sources source.Deps, service Player) {
	rootCmd.AddCommand(
		auth.NewCommand(rootFlags),
		config.NewCommand(rootFlags),
		debug.NewCommand(rootFlags),
		doctor.NewCommand(rootFlags),
		favorite.NewCommand(rootFlags),
		history.NewCommand(rootFlags),
		local.NewCommand(rootFlags),
		playlist.NewCommand(rootFlags),
		podcast.NewCommand(rootFlags),
		radio.NewCommand(rootFlags),
		scrobble.NewCommand(rootFlags),
		serve.NewCommand(rootFlags, serve.Service(service)),
		source.NewCommand(rootFlags, sources),
		theme.NewCommand(rootFlags),
		version.NewCommand(),
	)

	rootCmd.AddCommand(control.NewCommands(rootFlags)...)
}
